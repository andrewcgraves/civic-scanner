package httpclient

import (
	"net/http"
	"time"
)

type RedirectPolicy func(req *http.Request, via []*http.Request) error

func New(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

func Guarded(timeout time.Duration, transport *http.Transport, redirect RedirectPolicy) *http.Client {
	if transport == nil {
		panic("httpclient: Guarded needs a transport")
	}
	return &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: redirect}
}
