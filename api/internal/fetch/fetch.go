package fetch

import (
	"context"
	"net/http"
)

type Request struct {
	URL        string
	JSON       []byte
	MaxBytes   int64
	RawHTML    bool
	Validators Validators
}

type Validators struct {
	ETag         string
	LastModified string
}

func (v Validators) IsZero() bool {
	return v == Validators{}
}

type Response struct {
	Status      int
	ContentType string
	Body        []byte
	FinalURL    string
	Validators  Validators
}

func (r Response) NotModified() bool {
	return r.Status == http.StatusNotModified
}

type Fetcher interface {
	Fetch(ctx context.Context, req Request) (Response, error)
}
