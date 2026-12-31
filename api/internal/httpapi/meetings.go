package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

var meetingNotFound = v1.NotFoundJSONResponse{Code: "not_found", Message: "meeting not found"}

func (h *Handler) GetMeeting(ctx context.Context, req v1.GetMeetingRequestObject) (v1.GetMeetingResponseObject, error) {
	detail, err := h.store.GetLiveMeetingDetail(ctx, req.Id)
	if errors.Is(err, store.ErrNotFound) {
		return v1.GetMeeting404JSONResponse{NotFoundJSONResponse: meetingNotFound}, nil
	}
	if err != nil {
		h.logger.ErrorContext(ctx, "get meeting failed", "meeting_id", req.Id, "error", err)
		return v1.GetMeetingdefaultJSONResponse{StatusCode: http.StatusInternalServerError, Body: internalError}, nil
	}
	if !h.agencyVisible(ctx, detail.Agency.Slug) {
		return v1.GetMeeting404JSONResponse{NotFoundJSONResponse: meetingNotFound}, nil
	}
	return v1.GetMeeting200JSONResponse(h.apiMeetingDetail(detail)), nil
}

func (h *Handler) apiMeetingDetail(d store.MeetingDetail) v1.MeetingDetail {
	m := d.Meeting
	out := v1.MeetingDetail{
		Id:         m.ID,
		Agency:     apiAgency(d.Agency),
		Title:      m.Title,
		StartsAt:   m.StartsAt.UTC(),
		Status:     apiMeetingStatus(m.Status),
		Recordings: make([]v1.Recording, 0, len(d.Recordings)),
	}
	if sourceURL := m.SourceURL; sourceURL != "" {
		out.SourceUrl = &sourceURL
	}
	if m.Status == store.MeetingCancelled && m.CancelledAt != nil {
		out.CancelledAt = utcTime(*m.CancelledAt)
	}
	if a := d.Agenda; a != nil {
		out.Agenda = &v1.Agenda{
			Version:     int64(a.Version),
			DocumentUrl: a.SourceURL,
			Summary:     a.Summary,
			ChangeNote:  a.ChangeNote,
			FoundAt:     a.CreatedAt.UTC(),
		}
		if d.FirstAgendaFoundAt != nil {
			out.Agenda.FirstFoundAt = utcTime(*d.FirstAgendaFoundAt)
		}
	}
	for _, r := range d.Recordings {
		out.Recordings = append(out.Recordings, v1.Recording{
			SourceUrl:             r.Recording.SourceURL,
			FoundAt:               utcTime(r.Recording.CreatedAt),
			Transcript:            apiTranscript(r.Transcript),
			AudioPath:             h.recordingAudioPath(r.Recording),
			TranscriptUnavailable: transcriptUnavailable(r),
		})
	}
	return out
}

func transcriptUnavailable(r store.RecordingDetail) *bool {
	if r.Recording.Download.Failure != store.FailureRefused || r.Recording.Audio != nil || r.Transcript != nil {
		return nil
	}
	return new(true)
}

func apiTranscript(t *store.Transcript) *v1.Transcript {
	if t == nil {
		return nil
	}
	segments := make([]v1.TranscriptSegment, 0, len(t.Segments))
	for _, s := range t.Segments {
		segments = append(segments, v1.TranscriptSegment{StartMs: s.Start.Milliseconds(), EndMs: s.End.Milliseconds(), Text: s.Text})
	}
	return &v1.Transcript{Summary: t.Summary, Segments: segments, ReadyAt: utcTime(t.CreatedAt)}
}

func utcTime(t time.Time) *time.Time {
	utc := t.UTC()
	return &utc
}

func apiMeetingStatus(s store.MeetingStatus) v1.MeetingStatus {
	return v1.MeetingStatus(s)
}
