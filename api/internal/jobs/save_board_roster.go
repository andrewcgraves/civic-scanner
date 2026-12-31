package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/andrewcgraves/civic-scanner/api/internal/clock"
	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/sources"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const saveBoardRosterTimeout = 5 * time.Minute

type SaveBoardRosterArgs struct {
	MeetingID  uuid.UUID `json:"meeting_id"`
	AgencySlug string    `json:"agency_slug"`
	Manual     bool      `json:"manual,omitempty"`
}

func (SaveBoardRosterArgs) Kind() string { return "save_board_roster" }

func (a SaveBoardRosterArgs) InsertOpts() river.InsertOpts {
	if a.Manual {
		return river.InsertOpts{MaxAttempts: checkMaxAttempts, UniqueOpts: manualUniqueOpts()}
	}
	return river.InsertOpts{
		MaxAttempts: checkMaxAttempts,
		UniqueOpts:  river.UniqueOpts{ByArgs: true, ByPeriod: 24 * time.Hour, ByQueue: true},
	}
}

type EnqueueSaveBoardRoster struct {
	Queue    string
	Registry *sources.Registry
	Clock    clock.Clock
}

func (e EnqueueSaveBoardRoster) MeetingUpserted(ctx context.Context, tx pgx.Tx, m UpsertedMeeting) error {
	if _, ok := e.Registry.RosterReader(m.AgencySlug); !ok {
		return nil
	}
	if m.Meeting.Status == store.MeetingCancelled || m.Meeting.StartsAt.After(e.Clock.Now()) {
		return nil
	}
	client, err := river.ClientFromContextSafely[pgx.Tx](ctx)
	if err != nil {
		return err
	}
	_, err = client.InsertTx(ctx, tx, SaveBoardRosterArgs{
		MeetingID:  m.Meeting.ID,
		AgencySlug: m.AgencySlug,
		Manual:     m.Manual,
	}, &river.InsertOpts{Queue: e.Queue})
	if err != nil {
		return fmt.Errorf("enqueue save board roster: %w", err)
	}
	return nil
}

type SaveBoardRosterWorker struct {
	river.WorkerDefaults[SaveBoardRosterArgs]

	logger   *slog.Logger
	store    *store.Store
	registry *sources.Registry
	enabled  featureflags.Func
}

func (w *SaveBoardRosterWorker) Timeout(*river.Job[SaveBoardRosterArgs]) time.Duration {
	return saveBoardRosterTimeout
}

func (w *SaveBoardRosterWorker) Work(ctx context.Context, job *river.Job[SaveBoardRosterArgs]) error {
	args := job.Args
	logger := w.logger.With("meeting_id", args.MeetingID, "agency_slug", args.AgencySlug, "job_id", job.ID, "trigger", trigger(args.Manual))
	if !w.enabled(ctx, featureflags.CheckAgencies) {
		logger.InfoContext(ctx, "save board roster skipped: flag off", "flag", featureflags.CheckAgencies)
		return nil
	}
	reader, ok := w.registry.RosterReader(args.AgencySlug)
	if !ok {
		logger.InfoContext(ctx, "save board roster skipped: no roster reader")
		return nil
	}
	meeting, err := w.store.GetMeeting(ctx, args.MeetingID)
	if errors.Is(err, store.ErrNotFound) {
		return river.JobCancel(fmt.Errorf("meeting %s: %w", args.MeetingID, err))
	}
	if err != nil {
		return err
	}
	if !args.Manual {
		saved, err := w.store.BoardMembers(ctx, meeting.ID)
		if err != nil {
			return err
		}
		if len(saved) > 0 {
			logger.InfoContext(ctx, "save board roster skipped: already saved", "members", len(saved))
			return nil
		}
	}

	roster, err := reader.Roster(ctx, meeting.SourceID, meeting.StartsAt)
	if err == nil {
		err = roster.Validate()
	}
	if err != nil {
		logger.WarnContext(ctx, "board roster not saved", "error", err)
		return adapterError(args.AgencySlug, err)
	}
	err = w.store.ReplaceBoardMembers(ctx, meeting.ID, storedMembers(roster))
	if errors.Is(err, store.ErrNotFound) {
		return river.JobCancel(err)
	}
	if err != nil {
		return err
	}
	logger.InfoContext(ctx, "board roster saved", "members", len(roster.Members), "source", roster.Source)
	return nil
}

func storedMembers(roster sources.Roster) []store.BoardMember {
	members := make([]store.BoardMember, len(roster.Members))
	for i, m := range roster.Members {
		members[i] = store.BoardMember{
			Name:   m.Name,
			Seat:   m.Seat,
			Role:   store.BoardRole(m.Role),
			Voting: m.Voting,
			Source: string(roster.Source),
		}
	}
	return members
}
