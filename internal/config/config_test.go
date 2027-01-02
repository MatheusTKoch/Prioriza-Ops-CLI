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
	if cfg.LogsDir != DefaultLogsDir {
		t.Fatalf("logs dir: %q", cfg.LogsDir)
	}
	if !strings.HasPrefix(cfg.TabPasswordHash, "$2a$") && !strings.HasPrefix(cfg.TabPasswordHash, "$2b$") {
		t.Fatalf("tab password hash is not bcrypt: %q", cfg.TabPasswordHash)
	}
	if _, err := bcrypt.Cost([]byte(cfg.TabPasswordHash)); err != nil {
		t.Fatalf("tab password hash is not a valid bcrypt hash: %v", err)
	}
}

func TestUserDataDirOverrideAndPlatformPaths(t *testing.T) {
	dir := t.TempDir()
	SetUserDataDirOverride(dir)
	t.Cleanup(func() { SetUserDataDirOverride("") })

	got, err := UserDataDir()
	if err != nil {
		t.Fatalf("UserDataDir override: %v", err)
	}
	if got != dir {
		t.Fatalf("override UserDataDir = %q, want %q", got, dir)
	}

	win, err := userDataDirFor("windows", `C:\Users\ops\AppData\Roaming`, `C:\Users\ops`)
	if err != nil {
		t.Fatalf("windows UserDataDir: %v", err)
	}
	if win != filepath.Join(`C:\Users\ops\AppData\Roaming`, DataDirName) {
		t.Fatalf("windows data dir = %q", win)
	}

	linux, err := userDataDirFor("linux", "", "/home/ops")
	if err != nil {
		t.Fatalf("linux UserDataDir: %v", err)
	}
	if linux != filepath.Join("/home/ops", ".config", DataDirName) {
		t.Fatalf("linux data dir = %q", linux)
	}
}

func TestLoadOrCreateWritesDefaultsInUserDir(t *testing.T) {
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
	if written.LogsDir != DefaultLogsDir {
		t.Fatalf("created logs dir: %q", written.LogsDir)
	}
	if cfg.TabPasswordHash != want.TabPasswordHash {
		t.Fatalf("returned hash %q, want default hash", cfg.TabPasswordHash)
	}
	if strings.Contains(string(data), "tab_password:") {
		t.Fatal("created config must not store a plaintext tab password field")
	}
}

func TestLoadOrCreateIgnoresConfigBesideExe(t *testing.T) {
	userDir := t.TempDir()
	exeDir := t.TempDir()
	leftover := []byte("postgres:\n  host: leftover-host\nlogs_dir: logs\n")
	leftoverPath := filepath.Join(exeDir, FileName)
	if err := os.WriteFile(leftoverPath, leftover, 0o644); err != nil {
		t.Fatal(err)
	}

	SetUserDataDirOverride(userDir)
	t.Cleanup(func() { SetUserDataDirOverride("") })

	dataDir, err := UserDataDir()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadOrCreate(dataDir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if cfg.Postgres.Host != "localhost" {
		t.Fatalf("old config beside exe must be ignored, host=%q", cfg.Postgres.Host)
	}

	if _, err := os.Stat(filepath.Join(userDir, FileName)); err != nil {
		t.Fatalf("config must be created in the user data dir: %v", err)
	}
	gotLeftover, err := os.ReadFile(leftoverPath)
	if err != nil {
		t.Fatalf("old config beside exe must stay untouched: %v", err)
	}
	if string(gotLeftover) != string(leftover) {
		t.Fatalf("old config beside exe was changed: %q", gotLeftover)
	}
	entries, err := os.ReadDir(exeDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != FileName {
		t.Fatalf("exe dir should keep only the leftover config, got %#v", entries)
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

func TestLogsPathRelativeAndAbsolute(t *testing.T) {
	dataDir := t.TempDir()
	cfg := Default()
	got := cfg.LogsPath(dataDir)
	want := filepath.Join(dataDir, DefaultLogsDir)
	if got != want {
		t.Fatalf("relative LogsPath = %q, want %q", got, want)
	}

	cfg.LogsDir = "custom-logs"
	got = cfg.LogsPath(dataDir)
	want = filepath.Join(dataDir, "custom-logs")
	if got != want {
		t.Fatalf("custom relative LogsPath = %q, want %q", got, want)
	}

	absUnix := filepath.Join(dataDir, "abs-logs")
	cfg.LogsDir = absUnix
	got = cfg.LogsPath(dataDir)
	if got != absUnix {
		t.Fatalf("absolute Unix LogsPath = %q, want %q", got, absUnix)
	}

	cfg.LogsDir = `D:\Prioriza\logs`
	got = cfg.LogsPath(dataDir)
	if !strings.Contains(got, "Prioriza") || strings.Contains(got, dataDir) {
		t.Fatalf("absolute Windows LogsPath should keep the drive path, got %q", got)
	}

	cfg.LogsDir = ""
	got = cfg.LogsPath(dataDir)
	want = filepath.Join(dataDir, DefaultLogsDir)
	if got != want {
		t.Fatalf("empty LogsPath = %q, want %q", got, want)
	}
}

func TestLogsPathKeepsRelativeInsideDataDir(t *testing.T) {
	dataDir := t.TempDir()
	fallback := filepath.Join(dataDir, DefaultLogsDir)
	escapes := []string{
		"..",
		"../escaped-logs",
		`..\escaped-logs`,
		"foo/../../escaped-logs",
		`foo\..\..\escaped-logs`,
	}
	for _, logsDir := range escapes {
		cfg := Default()
		cfg.LogsDir = logsDir
		got := cfg.LogsPath(dataDir)
		if got != fallback {
			t.Fatalf("LogsPath(%q) = %q, want fallback %q", logsDir, got, fallback)
		}
		if err := ValidateLogsDir(logsDir, dataDir); err == nil {
			t.Fatalf("ValidateLogsDir(%q) should reject escape", logsDir)
		} else if !strings.Contains(err.Error(), "PriorizaOps") {
			t.Fatalf("ValidateLogsDir(%q) error = %q, want Portuguese PriorizaOps message", logsDir, err)
		}
		rel, err := filepath.Rel(dataDir, got)
		if err != nil {
			t.Fatal(err)
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			t.Fatalf("LogsPath(%q) escaped data dir: %q", logsDir, got)
		}
	}

	if err := ValidateLogsDir("custom-logs", dataDir); err != nil {
		t.Fatalf("relative path inside data dir: %v", err)
	}
	if err := ValidateLogsDir("", dataDir); err != nil {
		t.Fatalf("empty logs dir: %v", err)
	}
	if err := ValidateLogsDir(filepath.Join(dataDir, "abs-logs"), dataDir); err != nil {
		t.Fatalf("absolute unix logs dir: %v", err)
	}
	if err := ValidateLogsDir(`D:\Prioriza\logs`, dataDir); err != nil {
		t.Fatalf("absolute windows logs dir: %v", err)
	}
}
