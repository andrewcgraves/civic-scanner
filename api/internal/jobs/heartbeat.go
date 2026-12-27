package jobs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpclient"
)

const (
	heartbeatTimeout   = 10 * time.Second
	heartbeatBodyLimit = 4 << 10
)

type Heartbeat interface {
	Beat(ctx context.Context) error
}

type URLHeartbeat struct {
	URL    string
	Client *http.Client
}

func (h URLHeartbeat) Beat(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, heartbeatTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.URL, nil)
	if err != nil {
		return errors.New("heartbeat: invalid URL")
	}
	client := h.Client
	if client == nil {
		client = httpclient.New(heartbeatTimeout)
	}
	resp, err := client.Do(req)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			return fmt.Errorf("heartbeat: %w", urlErr.Err)
		}
		return fmt.Errorf("heartbeat: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, heartbeatBodyLimit))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("heartbeat: status %d", resp.StatusCode)
	}
	return nil
}
