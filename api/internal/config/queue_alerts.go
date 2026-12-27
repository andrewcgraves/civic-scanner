package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type QueueAlerts struct {
	URL Secret
}

func loadQueueAlerts() (QueueAlerts, error) {
	raw := strings.TrimSpace(os.Getenv("QUEUE_ALERT_URL"))
	if raw == "" {
		return QueueAlerts{}, nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		err = errors.New("must be a valid URL")
	case u.Scheme != "http" && u.Scheme != "https":
		err = errors.New("must be an http or https URL")
	case u.Host == "":
		err = errors.New("must have a host")
	case !validPort(u.Port()):
		err = errors.New("port must be between 1 and 65535")
	}
	if err != nil {
		return QueueAlerts{}, fmt.Errorf("QUEUE_ALERT_URL: %w", err)
	}
	return QueueAlerts{URL: NewSecret(raw)}, nil
}
