package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	v1 "github.com/andrewcgraves/civic-scanner/api/internal/httpapi/v1"
)

const (
	publicListCacheControl   = "public, max-age=300"
	personalListCacheControl = "private, no-store"
	etagHashBytes            = 16
)

func bodyETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:etagHashBytes]) + `"`
}

type publicList struct {
	etag         string
	cacheControl string
	notModified  bool
}

func listCacheControl(ctx context.Context) string {
	if _, err := IdentityFrom(ctx); err != nil {
		return publicListCacheControl
	}
	return personalListCacheControl
}

func validatePublicList(ctx context.Context, body any, ifNoneMatch *string) (publicList, error) {
	encoded, err := json.Marshal(body)
	if err != nil {
		return publicList{}, err
	}
	etag := bodyETag(encoded)
	return publicList{etag: etag, cacheControl: listCacheControl(ctx), notModified: ifNoneMatch != nil && etagMatches(*ifNoneMatch, etag)}, nil
}

func (p publicList) cacheHeaders() (etag, cacheControl *string) {
	tag, control := p.etag, p.cacheControl
	return &tag, &control
}

func (p publicList) notModifiedResponse() v1.NotModifiedResponse {
	etag, cacheControl := p.cacheHeaders()
	return v1.NotModifiedResponse{Headers: v1.NotModifiedResponseHeaders{ETag: etag, CacheControl: cacheControl}}
}
