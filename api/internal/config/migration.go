package config

import "time"

const (
	defaultMigrationLockTimeout      = "5s"
	defaultMigrationStatementTimeout = "2m"
)

type Migration struct {
	LockTimeout      time.Duration
	StatementTimeout time.Duration
}

func loadMigration() (Migration, error) {
	lock, err := positiveDuration("MIGRATE_LOCK_TIMEOUT", defaultMigrationLockTimeout)
	if err != nil {
		return Migration{}, err
	}
	statement, err := positiveDuration("MIGRATE_STATEMENT_TIMEOUT", defaultMigrationStatementTimeout)
	if err != nil {
		return Migration{}, err
	}
	return Migration{LockTimeout: lock, StatementTimeout: statement}, nil
}
