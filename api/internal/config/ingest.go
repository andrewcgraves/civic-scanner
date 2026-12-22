package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const DefaultAgendaRefreshGrace = 48 * time.Hour

type Ingest struct {
	CheckHourUTC       int
	AgendaRefreshGrace time.Duration
	HeartbeatURL       Secret
}

func loadIngest() (Ingest, error) {
	hour, err := strconv.Atoi(envOr("INGEST_CHECK_HOUR_UTC", "13"))
	if err != nil {
		return Ingest{}, fmt.Errorf("INGEST_CHECK_HOUR_UTC: %w", err)
	}
	if hour < 0 || hour > 23 {
		return Ingest{}, fmt.Errorf("INGEST_CHECK_HOUR_UTC: must be 0 to 23, got %d", hour)
	}
	grace, err := positiveDuration("INGEST_AGENDA_REFRESH_GRACE", DefaultAgendaRefreshGrace.String())
	if err != nil {
		return Ingest{}, err
	}
	heartbeat, err := loadHeartbeatURL()
	if err != nil {
		return Ingest{}, err
	}
	return Ingest{CheckHourUTC: hour, AgendaRefreshGrace: grace, HeartbeatURL: heartbeat}, nil
}

func loadHeartbeatURL() (Secret, error) {
	raw := strings.TrimSpace(os.Getenv("INGEST_HEARTBEAT_URL"))
	if raw == "" {
		return Secret{}, nil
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
		return Secret{}, fmt.Errorf("INGEST_HEARTBEAT_URL: %w", err)
	}
	return NewSecret(raw), nil
}
