package assets

import (
	"bytes"
	"testing"
)

func TestEmbeddedPostgreSQLFiles(t *testing.T) {
	pg, err := PostgreSQLConf()
	if err != nil {
		t.Fatalf("postgresql.conf: %v", err)
	}
	hba, err := PgHBAConf()
	if err != nil {
		t.Fatalf("pg_hba.conf: %v", err)
	}
	if len(pg) == 0 || len(hba) == 0 {
		t.Fatal("embedded assets must not be empty")
	}
	if !bytes.Contains(pg, []byte("listen_addresses = '*'")) {
		t.Fatal("postgresql.conf missing expected listen_addresses")
	}
	if !bytes.Contains(hba, []byte("scram-sha-256")) {
		t.Fatal("pg_hba.conf missing expected auth method")
	}
}
