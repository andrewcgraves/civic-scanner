package config

import "strconv"

const (
	PostgresMaxConnections  = 100
	APIDatabaseMaxConns     = 10
	WorkerDatabaseMaxConns  = 30
	MigrateDatabaseMaxConns = 4
)

func DatabaseMaxConns(fallback int32) (int32, error) {
	n, err := boundedInt("DATABASE_MAX_CONNS", strconv.Itoa(int(fallback)), 1, PostgresMaxConnections)
	if err != nil {
		return 0, err
	}
	return int32(n), nil
}
