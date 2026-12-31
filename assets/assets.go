package assets

import "embed"

// FS holds the PostgreSQL configuration files copied from the operational scripts.
//
//go:embed postgresql.conf pg_hba.conf
var FS embed.FS

const (
	PostgreSQLConfName = "postgresql.conf"
	PgHBAConfName      = "pg_hba.conf"
)

func PostgreSQLConf() ([]byte, error) {
	return FS.ReadFile(PostgreSQLConfName)
}

func PgHBAConf() ([]byte, error) {
	return FS.ReadFile(PgHBAConfName)
}
