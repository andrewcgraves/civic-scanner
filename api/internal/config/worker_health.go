package config

import (
	"errors"
	"os"
	"strings"
)

type WorkerHealth struct {
	Port string
}

func (w WorkerHealth) Enabled() bool { return w.Port != "" }

func loadWorkerHealth() (WorkerHealth, error) {
	port := strings.TrimSpace(os.Getenv("WORKER_HEALTH_PORT"))
	if port != "" && !validPort(port) {
		return WorkerHealth{}, errors.New("WORKER_HEALTH_PORT must be a port number from 1 to 65535")
	}
	return WorkerHealth{Port: port}, nil
}
