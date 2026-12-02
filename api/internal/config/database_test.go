package config

import "testing"

func TestDatabaseMaxConnsDefaults(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "")
	for _, fallback := range []int32{APIDatabaseMaxConns, WorkerDatabaseMaxConns} {
		got, err := DatabaseMaxConns(fallback)
		if err != nil {
			t.Fatalf("DatabaseMaxConns(%d): %v", fallback, err)
		}
		if got != fallback {
			t.Errorf("DatabaseMaxConns(%d) = %d, want the default", fallback, got)
		}
	}
}

func TestDatabaseMaxConnsOverride(t *testing.T) {
	t.Setenv("DATABASE_MAX_CONNS", "7")
	got, err := DatabaseMaxConns(WorkerDatabaseMaxConns)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Errorf("DatabaseMaxConns = %d, want 7", got)
	}
}

func TestDatabaseMaxConnsRejectsBadValues(t *testing.T) {
	for _, value := range []string{"0", "-1", "101", "many"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("DATABASE_MAX_CONNS", value)
			if _, err := DatabaseMaxConns(APIDatabaseMaxConns); err == nil {
				t.Errorf("DatabaseMaxConns with DATABASE_MAX_CONNS=%s succeeded", value)
			}
		})
	}
}

func TestDatabasePoolDefaultsFitPostgres(t *testing.T) {
	const (
		superuserReserved = 3
		manualSessions    = 5
		overlappingDeploy = 2
		migratingServices = 2
	)
	used := overlappingDeploy*(APIDatabaseMaxConns+WorkerDatabaseMaxConns) + migratingServices*MigrateDatabaseMaxConns
	if limit := PostgresMaxConnections - superuserReserved - manualSessions; used > limit {
		t.Errorf("API, worker and migrate pools can open %d connections, want at most %d", used, limit)
	}
}
