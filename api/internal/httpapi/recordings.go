package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
	"github.com/andrewcgraves/civic-scanner/api/internal/storage"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

const (
	audioLinkLifetime = 12 * time.Hour
	audioContentType  = "audio/mpeg"
)

type AudioLinker interface {
	PresignGet(ctx context.Context, key string, link storage.LinkOptions) (string, error)
}

func WithAudio(linker AudioLinker) HandlerOption { return func(h *Handler) { h.audio = linker } }

var recordingAudioNotFound = v1.GetRecordingAudio404JSONResponse{
	NotFoundJSONResponse: v1.NotFoundJSONResponse{Code: "not_found", Message: "recording audio not found"},
}

func (h *Handler) GetRecordingAudio(ctx context.Context, req v1.GetRecordingAudioRequestObject) (v1.GetRecordingAudioResponseObject, error) {
	if h.audio == nil {
		return recordingAudioNotFound, nil
	}
	audio, err := h.store.GetLiveRecordingAudio(ctx, req.Id)
	if errors.Is(err, store.ErrNotFound) {
		return recordingAudioNotFound, nil
	}
	if err != nil {
		h.logger.ErrorContext(ctx, "get recording audio failed", "recording_id", req.Id, "error", err)
		return v1.GetRecordingAudiodefaultJSONResponse{StatusCode: http.StatusInternalServerError, Body: internalError}, nil
	}
	link, err := h.audio.PresignGet(ctx, audio.Key, storage.LinkOptions{Expires: audioLinkLifetime, ContentType: audioContentType})
	if err != nil {
		h.logger.ErrorContext(ctx, "link recording audio failed", "recording_id", req.Id, "error", err)
		return v1.GetRecordingAudiodefaultJSONResponse{StatusCode: http.StatusInternalServerError, Body: internalError}, nil
	}
	return v1.GetRecordingAudio302Response{Headers: v1.GetRecordingAudio302ResponseHeaders{Location: &link}}, nil
}

func (h *Handler) recordingAudioPath(r store.Recording) *string {
	if h.audio == nil || r.Audio == nil {
		return nil
	}
	path := "/recordings/" + r.ID.String() + "/audio"
	return &path
}
