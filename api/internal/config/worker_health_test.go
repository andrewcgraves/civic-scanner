package config

import "testing"

func TestLoadWorkerHealth(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	for value, want := range map[string]string{"": "", " 8081 ": "8081", "65535": "65535"} {
		t.Setenv("WORKER_HEALTH_PORT", value)
		cfg, err := Load()
		if err != nil {
			t.Fatalf("WORKER_HEALTH_PORT=%q: %v", value, err)
		}
		if cfg.WorkerHealth.Port != want || cfg.WorkerHealth.Enabled() != (want != "") {
			t.Errorf("WORKER_HEALTH_PORT=%q: WorkerHealth = %+v", value, cfg.WorkerHealth)
		}
	}
	for _, value := range []string{"0", "65536", "http", "-1"} {
		t.Setenv("WORKER_HEALTH_PORT", value)
		if _, err := Load(); err == nil || err.Error() != "WORKER_HEALTH_PORT must be a port number from 1 to 65535" {
			t.Errorf("WORKER_HEALTH_PORT=%q: err = %v", value, err)
		}
	}
}
