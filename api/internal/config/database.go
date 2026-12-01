package config

import (
	"fmt"
	"strconv"
)

const (
	PostgresMaxConnections  = 100
	APIDatabaseMaxConns     = 10
	WorkerDatabaseMaxConns  = 30
	MigrateDatabaseMaxConns = 4
)

func DatabaseMaxConns(fallback int32) (int32, error) {
	n, err := strconv.ParseInt(envOr("DATABASE_MAX_CONNS", strconv.Itoa(int(fallback))), 10, 32)
	if err != nil {
		return 0, fmt.Errorf("DATABASE_MAX_CONNS: %w", err)
	}
	if n < 1 || n > PostgresMaxConnections {
		return 0, fmt.Errorf("DATABASE_MAX_CONNS: must be from 1 to %d, got %d", PostgresMaxConnections, n)
	}
	return int32(n), nil
}
