package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/andrewcgraves/civic-scanner/api/internal/httpclient"
)

const (
	alertTimeout   = 10 * time.Second
	alertBodyLimit = 4 << 10
)

type Alert struct {
	Text      string `json:"text"`
	Queue     string `json:"queue,omitempty"`
	Metric    string `json:"metric"`
	Value     string `json:"value"`
	Threshold string `json:"threshold"`
}

type Alerter interface {
	Alert(ctx context.Context, alert Alert) error
}

type URLAlerter struct {
	URL    string
	Client *http.Client
}

func (a URLAlerter) Alert(ctx context.Context, alert Alert) error {
	body, err := json.Marshal(alert)
	if err != nil {
		return fmt.Errorf("alert: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, alertTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("alert: invalid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	client := a.Client
	if client == nil {
		client = httpclient.New(alertTimeout)
	}
	resp, err := client.Do(req)
	if err != nil {
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			return fmt.Errorf("alert: %w", urlErr.Err)
		}
		return fmt.Errorf("alert: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, alertBodyLimit))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("alert: status %d", resp.StatusCode)
	}
	return nil
}
