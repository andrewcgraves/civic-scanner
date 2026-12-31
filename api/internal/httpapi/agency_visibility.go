package httpapi

import (
	"context"

	"github.com/andrewcgraves/civic-scanner/api/internal/featureflags"
	"github.com/andrewcgraves/civic-scanner/api/internal/store"
)

func (h *Handler) agencyVisible(ctx context.Context, slug string) bool {
	flag, hidden := featureflags.AgencyVisibility(slug)
	return !hidden || h.enabled(ctx, flag)
}

func (h *Handler) visibleAgency(ctx context.Context, slug string) (store.Agency, error) {
	if !h.agencyVisible(ctx, slug) {
		return store.Agency{}, store.ErrNotFound
	}
	return h.store.GetLiveAgency(ctx, slug)
}
