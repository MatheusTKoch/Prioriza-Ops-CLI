package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
	"gopkg.in/yaml.v3"
)

func TestDefaultValues(t *testing.T) {
	cfg := Default()

	if cfg.Postgres.Bin != `C:\Program Files\PostgreSQL\17\bin` {
		t.Fatalf("postgres bin: %q", cfg.Postgres.Bin)
	}
	if cfg.Postgres.Data != `C:\Program Files\PostgreSQL\17\data` {
		t.Fatalf("postgres data: %q", cfg.Postgres.Data)
	}
	if cfg.Postgres.Service != "postgresql-x64-17" {
		t.Fatalf("postgres service: %q", cfg.Postgres.Service)
	}
	if cfg.Postgres.Host != "localhost" || cfg.Postgres.Port != 5432 || cfg.Postgres.User != "postgres" {
		t.Fatalf("postgres connection defaults: %+v", cfg.Postgres)
	}
	if cfg.Postgres.Password != "masterkey" {
		t.Fatalf("postgres password default mismatch")
	}
	if cfg.Postgres.BackupDB != "prioriza" || cfg.Postgres.RestoreDB != "correcao" {
		t.Fatalf("postgres db defaults: %+v", cfg.Postgres)
	}
	if cfg.Firebird.Bin != `C:\Program Files\Firebird\Firebird_3_0` {
		t.Fatalf("firebird bin: %q", cfg.Firebird.Bin)
	}
	if cfg.Firebird.DataDir != `C:\Prioriza\dados` || cfg.Firebird.Database != "loja_.FDB" {
		t.Fatalf("firebird paths: %+v", cfg.Firebird)
	}
	if cfg.Firebird.User != "SYSDBA" || cfg.Firebird.Password != "masterkey" {
		t.Fatalf("firebird credentials: %+v", cfg.Firebird)
	}
	if cfg.OpenSSL != `C:\OpenSSL\SSL\openssl.exe` {
		t.Fatalf("openssl: %q", cfg.OpenSSL)
	}
	if cfg.PriorizaExeDir != `C:\Prioriza\exe` || cfg.SQLBackupDir != `C:\GEN\Backup` {
		t.Fatalf("prioriza paths: exe=%q backup=%q", cfg.PriorizaExeDir, cfg.SQLBackupDir)
	}
	if cfg.MonitorService != "prioriza_monitor_apps" {
		t.Fatalf("monitor service: %q", cfg.MonitorService)
	}
	if cfg.Integrators == nil || len(cfg.Integrators) != 0 {
		t.Fatalf("integrators should be an empty list, got %#v", cfg.Integrators)
	}
	if cfg.LogsDir != "logs" {
		t.Fatalf("logs dir: %q", cfg.LogsDir)
	}
	if !strings.HasPrefix(cfg.TabPasswordHash, "$2a$") && !strings.HasPrefix(cfg.TabPasswordHash, "$2b$") {
		t.Fatalf("tab password hash is not bcrypt: %q", cfg.TabPasswordHash)
	}
	if _, err := bcrypt.Cost([]byte(cfg.TabPasswordHash)); err != nil {
		t.Fatalf("tab password hash is not a valid bcrypt hash: %v", err)
	}
}

func TestLoadOrCreateWritesDefaults(t *testing.T) {
	dir := t.TempDir()

	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("created config missing: %v", err)
	}

	var written Config
	if err := yaml.Unmarshal(data, &written); err != nil {
		t.Fatalf("created yaml: %v", err)
	}

	want := Default()
	if written.TabPasswordHash != want.TabPasswordHash {
		t.Fatalf("created hash %q, want default hash", written.TabPasswordHash)
	}
	if written.Postgres.Bin != want.Postgres.Bin || written.Firebird.Database != want.Firebird.Database {
		t.Fatalf("created config does not match defaults: %+v", written)
	}
	if cfg.TabPasswordHash != want.TabPasswordHash {
		t.Fatalf("returned hash %q, want default hash", cfg.TabPasswordHash)
	}
	if strings.Contains(string(data), "tab_password:") {
		t.Fatal("created config must not store a plaintext tab password field")
	}
}

func TestLoadReadsExistingFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadOrCreate(dir); err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Postgres.Service != "postgresql-x64-17" {
		t.Fatalf("loaded service: %q", cfg.Postgres.Service)
	}
}

func TestLoadOverridesDefaults(t *testing.T) {
	dir := t.TempDir()
	override := []byte(`
postgres:
  host: 10.0.0.8
  port: 5433
  password: other-secret
  backup_db: outro
firebird:
  database: teste.FDB
openssl: D:\tools\openssl.exe
integrators:
  - extra_service
logs_dir: custom-logs
`)
	if err := os.WriteFile(filepath.Join(dir, FileName), override, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Postgres.Host != "10.0.0.8" || cfg.Postgres.Port != 5433 {
		t.Fatalf("postgres override: %+v", cfg.Postgres)
	}
	if cfg.Postgres.Password != "other-secret" || cfg.Postgres.BackupDB != "outro" {
		t.Fatalf("postgres credential/db override: %+v", cfg.Postgres)
	}
	if cfg.Postgres.User != "postgres" {
		t.Fatalf("missing keys should keep defaults, user=%q", cfg.Postgres.User)
	}
	if cfg.Firebird.Database != "teste.FDB" {
		t.Fatalf("firebird db override: %q", cfg.Firebird.Database)
	}
	if cfg.OpenSSL != `D:\tools\openssl.exe` {
		t.Fatalf("openssl override: %q", cfg.OpenSSL)
	}
	if len(cfg.Integrators) != 1 || cfg.Integrators[0] != "extra_service" {
		t.Fatalf("integrators override: %#v", cfg.Integrators)
	}
	if cfg.LogsDir != "custom-logs" {
		t.Fatalf("logs dir override: %q", cfg.LogsDir)
	}
	if cfg.TabPasswordHash != Default().TabPasswordHash {
		t.Fatal("missing tab hash should keep the default hash")
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil {
		t.Fatal("expected error when config.yaml is missing")
	}
}

func TestLoadAcceptsCRLFYAML(t *testing.T) {
	dir := t.TempDir()
	override := []byte("postgres:\r\n  host: 10.0.0.9\r\n  port: 5434\r\nlogs_dir: custom-logs\r\n")
	if err := os.WriteFile(filepath.Join(dir, FileName), override, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(dir)
	if err != nil {
		t.Fatalf("Load CRLF yaml: %v", err)
	}
	if cfg.Postgres.Host != "10.0.0.9" || cfg.Postgres.Port != 5434 {
		t.Fatalf("CRLF override: %+v", cfg.Postgres)
	}
	if cfg.LogsDir != "custom-logs" {
		t.Fatalf("logs dir: %q", cfg.LogsDir)
	}
}

func TestLogsPathRelativeAndWindowsAbsolute(t *testing.T) {
	exeDir := t.TempDir()
	cfg := Default()
	got := cfg.LogsPath(exeDir)
	want := filepath.Join(exeDir, "logs")
	if got != want {
		t.Fatalf("relative LogsPath = %q, want %q", got, want)
	}

	cfg.LogsDir = `D:\Prioriza\logs`
	got = cfg.LogsPath(exeDir)
	if !strings.Contains(got, "Prioriza") || strings.Contains(got, exeDir) {
		t.Fatalf("absolute Windows LogsPath should keep the drive path, got %q", got)
	}
}
