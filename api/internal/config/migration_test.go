package config

import (
	"testing"
	"time"
)

func clearMigrationEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("MIGRATE_LOCK_TIMEOUT", "")
	t.Setenv("MIGRATE_STATEMENT_TIMEOUT", "")
}

func TestLoadMigrationDefaults(t *testing.T) {
	clearMigrationEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Migration{LockTimeout: 5 * time.Second, StatementTimeout: 2 * time.Minute}
	if cfg.Migration != want {
		t.Errorf("Migration = %+v, want %+v", cfg.Migration, want)
	}
}

func TestLoadMigrationOverrides(t *testing.T) {
	clearMigrationEnv(t)
	t.Setenv("MIGRATE_LOCK_TIMEOUT", "250ms")
	t.Setenv("MIGRATE_STATEMENT_TIMEOUT", "30s")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := Migration{LockTimeout: 250 * time.Millisecond, StatementTimeout: 30 * time.Second}
	if cfg.Migration != want {
		t.Errorf("Migration = %+v, want %+v", cfg.Migration, want)
	}
}

func TestLoadMigrationRejectsBadValues(t *testing.T) {
	tests := map[string]string{
		"MIGRATE_LOCK_TIMEOUT":      "0s",
		"MIGRATE_STATEMENT_TIMEOUT": "forever",
	}
	for key, value := range tests {
		clearMigrationEnv(t)
		t.Setenv(key, value)
		if _, err := Load(); err == nil {
			t.Errorf("%s=%q: Load succeeded, want error", key, value)
		}
	}
}
