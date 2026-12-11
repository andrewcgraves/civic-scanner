package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/llm"
	"github.com/andrewcgraves/civic-scanner/api/internal/llm/llmtest"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const ownerFocus = "Student fares on the A Line"

type fakePromptStore struct {
	delivery   store.WebhookDelivery
	err        error
	agenda     store.AgendaVersion
	agendaErr  error
	transcript store.Transcript
	runs       []store.DirectedRunInput
	recordErr  error
}

func (s *fakePromptStore) WebhookDelivery(context.Context, store.WebhookSubscriptionID, store.EventID) (store.WebhookDelivery, error) {
	return s.delivery, s.err
}

func (s *fakePromptStore) GetAgendaVersion(context.Context, uuid.UUID) (store.AgendaVersion, error) {
	return s.agenda, s.agendaErr
}

func (s *fakePromptStore) GetTranscriptByID(context.Context, uuid.UUID) (store.Transcript, error) {
	return s.transcript, nil
}

func (s *fakePromptStore) RecordDirectedRun(_ context.Context, in store.DirectedRunInput) (store.DirectedRun, error) {
	s.runs = append(s.runs, in)
	return store.DirectedRun{}, s.recordErr
}

func (s *fakePromptStore) RecordDirectedRunTx(ctx context.Context, _ pgx.Tx, in store.DirectedRunInput) (store.DirectedRun, error) {
	return s.RecordDirectedRun(ctx, in)
}

func directedFixture(t *testing.T) store.WebhookDelivery {
	t.Helper()
	payload, _ := json.Marshal(store.AgendaEventPayload{AgendaVersionID: uuid.New(), Version: 1})
	focus := ownerFocus
	return store.WebhookDelivery{
		SubscriptionID: store.WebhookSubscriptionID{UUID: uuid.New()},
		UserID:         store.UserID{UUID: uuid.New()},
		WorkOSUserID:   "user_paid",
		Plan:           store.PlanPaid,
		URL:            "https://hooks.example/a",
		PayloadVersion: "v1",
		Status:         store.WebhookActive,
		Prompt:         &focus,
		Event:          store.MeetingEvent{ID: store.EventID{UUID: uuid.New()}, Type: store.EventAgendaPublished, Payload: payload, OccurredAt: webhookNow},
		AgencySlug:     "agency",
		AgencyName:     "Agency",
		Meeting:        store.Meeting{ID: uuid.New(), Title: "Board", StartsAt: webhookNow},
	}
}

func promptWorker(st *fakePromptStore, client llm.Client, logs *bytes.Buffer) *RunDirectedPromptsWorker {
	logger := discard
	if logs != nil {
		logger = slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}
	return &RunDirectedPromptsWorker{
		logger:  logger,
		store:   st,
		llm:     client,
		enabled: func(context.Context, featureflags.Key) bool { return true },
	}
}

func promptJob(attempt int) *river.Job[RunDirectedPromptsArgs] {
	return &river.Job[RunDirectedPromptsArgs]{JobRow: &rivertype.JobRow{ID: 9, Attempt: attempt, MaxAttempts: directedPromptAttempts}}
}

func TestRunDirectedPromptsArgs(t *testing.T) {
	if kind := (RunDirectedPromptsArgs{}).Kind(); kind != "run_paid_prompts" {
		t.Errorf("Kind() = %q", kind)
	}
	if opts := (RunDirectedPromptsArgs{}).InsertOpts(); opts.MaxAttempts != directedPromptAttempts || !opts.UniqueOpts.ByArgs || !opts.UniqueOpts.ByQueue {
		t.Errorf("InsertOpts() = %+v", opts)
	}
	if got := (&RunDirectedPromptsWorker{llmTimeout: defaultLLMTimeout}).Timeout(nil); got != defaultLLMTimeout+summarizeTimeoutMargin {
		t.Errorf("Timeout = %v", got)
	}
}

func TestRunDirectedPromptsSkipsWhatShouldNotBeRead(t *testing.T) {
	for name, change := range map[string]func(*fakePromptStore, *RunDirectedPromptsWorker){
		"gone":   func(s *fakePromptStore, _ *RunDirectedPromptsWorker) { s.err = store.ErrNotFound },
		"paused": func(s *fakePromptStore, _ *RunDirectedPromptsWorker) { s.delivery.Status = store.WebhookPaused },
		"free plan": func(s *fakePromptStore, w *RunDirectedPromptsWorker) {
			s.delivery.Plan = store.PlanFree
			w.enabled = func(_ context.Context, flag featureflags.Key) bool { return flag != featureflags.PlanGranted }
		},
		"webhooks off": func(_ *fakePromptStore, w *RunDirectedPromptsWorker) {
			w.enabled = func(_ context.Context, flag featureflags.Key) bool { return flag != featureflags.WebhookSubscriptions }
		},
		"already not relevant": func(s *fakePromptStore, _ *RunDirectedPromptsWorker) {
			outcome := store.DirectedNotRelevant
			s.delivery.DirectedOutcome = &outcome
		},
	} {
		st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: agendaText}}
		fake := llmtest.Returning(`{"relevant": true, "message": "x"}`)
		w := promptWorker(st, fake, nil)
		change(st, w)
		if err := w.Work(t.Context(), promptJob(1)); err != nil || len(fake.Calls()) != 0 || len(st.runs) != 0 {
			t.Errorf("%s: Work = %v, calls %d, runs %d", name, err, len(fake.Calls()), len(st.runs))
		}
	}
}

const agendaText = "REGULAR BOARD MEETING\n1. Approve the minutes\n2. Adopt the 2027 budget"

func TestRunDirectedPromptsStoresNothingRelevantWithItsTokens(t *testing.T) {
	st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: agendaText}}
	fake := &llmtest.Fake{Respond: func(llm.Request) (llm.Response, error) {
		return llm.Response{Text: `{"relevant": false, "message": ""}`, FinishReason: "stop", Model: "anthropic/strong", Usage: llm.Usage{InputTokens: 1200, OutputTokens: 9}}, nil
	}}
	var logs bytes.Buffer

	if err := promptWorker(st, fake, &logs).Work(t.Context(), promptJob(1)); err != nil {
		t.Fatalf("Work = %v", err)
	}

	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Tier != llm.TierStrong || !strings.Contains(calls[0].User, ownerFocus) || !strings.Contains(calls[0].User, "Adopt the 2027 budget") {
		t.Fatalf("calls = %+v", calls)
	}
	want := store.DirectedRunInput{
		SubscriptionID: st.delivery.SubscriptionID, EventID: st.delivery.Event.ID, Outcome: store.DirectedNotRelevant,
		Model: "anthropic/strong", Calls: 1, InputTokens: 1200, OutputTokens: 9,
	}
	if len(st.runs) != 1 || st.runs[0] != want {
		t.Errorf("runs = %+v, want %+v", st.runs, want)
	}
	if !strings.Contains(logs.String(), "nothing relevant") || strings.Contains(logs.String(), "A Line") {
		t.Errorf("logs = %s", logs.String())
	}
}

func TestRunDirectedPromptsRunsForAGrantedFreeUser(t *testing.T) {
	st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: agendaText}}
	st.delivery.Plan = store.PlanFree
	fake := llmtest.Returning(`{"relevant": false, "message": ""}`)
	if err := promptWorker(st, fake, nil).Work(t.Context(), promptJob(1)); err != nil {
		t.Fatalf("Work = %v", err)
	}
	if len(fake.Calls()) != 1 || len(st.runs) != 1 {
		t.Errorf("calls %d, runs %d, want the prompt run", len(fake.Calls()), len(st.runs))
	}
}

func TestRunDirectedPromptsReadsTheTranscriptOfATranscriptEvent(t *testing.T) {
	d := directedFixture(t)
	d.Event.Type = store.EventTranscriptReady
	d.Event.Payload, _ = json.Marshal(store.TranscriptEventPayload{TranscriptID: uuid.New(), RecordingID: uuid.New()})
	st := &fakePromptStore{delivery: d, transcript: store.Transcript{Text: "The board voted to keep student fares at one dollar."}}
	fake := llmtest.Returning(`{"relevant": false, "message": ""}`)

	if err := promptWorker(st, fake, nil).Work(t.Context(), promptJob(1)); err != nil {
		t.Fatal(err)
	}
	if calls := fake.Calls(); len(calls) != 1 || !strings.Contains(calls[0].User, "keep student fares") || !strings.Contains(calls[0].System, "automatic transcript") {
		t.Errorf("calls = %+v", calls)
	}
}

func TestRunDirectedPromptsWithoutSourceTextCallsNoModel(t *testing.T) {
	st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: " \n "}}
	fake := llmtest.Returning("never")

	if err := promptWorker(st, fake, nil).Work(t.Context(), promptJob(1)); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls()) != 0 || len(st.runs) != 1 || st.runs[0].Outcome != store.DirectedNotRelevant || st.runs[0].Calls != 0 {
		t.Errorf("calls %d, runs %+v", len(fake.Calls()), st.runs)
	}
}

func TestRunDirectedPromptsCancelsWhenTheSourceIsGone(t *testing.T) {
	for name, change := range map[string]func(*fakePromptStore){
		"agenda gone":   func(s *fakePromptStore) { s.agendaErr = store.ErrNotFound },
		"unknown event": func(s *fakePromptStore) { s.delivery.Event.Type = "meeting_moved" },
		"bad payload":   func(s *fakePromptStore) { s.delivery.Event.Payload = []byte(`{}`) },
	} {
		st := &fakePromptStore{delivery: directedFixture(t)}
		change(st)
		if err := promptWorker(st, llmtest.Returning("never"), nil).Work(t.Context(), promptJob(1)); !isCancel(err) {
			t.Errorf("%s: Work = %v, want a cancel", name, err)
		}
	}
}

func TestRunDirectedPromptsRetriesAFailureAndRecordsItsTokens(t *testing.T) {
	st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: agendaText}}
	fake := &llmtest.Fake{Respond: func(llm.Request) (llm.Response, error) {
		return llm.Response{Text: "Student fares drop.", FinishReason: "stop", Usage: llm.Usage{InputTokens: 700, OutputTokens: 5}}, nil
	}}

	err := promptWorker(st, fake, nil).Work(t.Context(), promptJob(1))

	if err == nil || isCancel(err) || isSnooze(err) {
		t.Fatalf("Work = %v, want a retryable error", err)
	}
	if len(st.runs) != 1 || st.runs[0].Outcome != "" || st.runs[0].InputTokens != 700 || st.runs[0].Calls != 1 {
		t.Errorf("runs = %+v, want the usage recorded without an outcome", st.runs)
	}
}

func TestRunDirectedPromptsWaitsForTheLLM(t *testing.T) {
	for name, client := range map[string]llm.Client{
		"no client":      nil,
		"not configured": llmtest.Failing(llm.ErrNotConfigured),
		"account":        llmtest.Failing(&llm.Error{StatusCode: http.StatusPaymentRequired, Account: true, Err: errors.New("spend limit reached")}),
	} {
		st := &fakePromptStore{delivery: directedFixture(t), agenda: store.AgendaVersion{Text: agendaText}}
		if err := promptWorker(st, client, nil).Work(t.Context(), promptJob(1)); !isSnooze(err) {
			t.Errorf("%s: Work = %v, want a snooze", name, err)
		}
		if len(st.runs) != 0 {
			t.Errorf("%s: runs = %+v", name, st.runs)
		}
	}
}
