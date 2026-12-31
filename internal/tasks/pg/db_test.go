package pg

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestBackupDumpVerifiesDBThenDumpArgs(t *testing.T) {
	cfg, dest := fakeDumpEnv(t)
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, opts winops.Options) (winops.Result, error) {
		if toolBase(name) == "pg_dump" {
			file := dumpFileFromArgs(args)
			if err := os.WriteFile(file, []byte("dump"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if !envHasPassword(opts.Env, cfg.Postgres.Password) {
			t.Fatalf("PGPASSWORD missing from env: %#v", opts.Env)
		}
		if argsContain(args, cfg.Postgres.Password) {
			t.Fatalf("password leaked in argv: %#v", args)
		}
		return winops.Result{Stdout: "ok"}, nil
	}}
	rep := &job.RecordingReporter{}
	now := time.Date(2026, 12, 28, 21, 15, 0, 0, time.UTC)

	err := BackupDump(context.Background(), cfg, DumpBackupInput{
		Conn:    connFromConfig(cfg),
		DBName:  "prioriza",
		DestDir: dest,
	}, DumpBackupDeps{Cmd: cmd, Now: func() time.Time { return now }}, rep)
	if err != nil {
		t.Fatalf("BackupDump: %v", err)
	}

	calls := cmd.Snapshot()
	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2: %#v", len(calls), calls)
	}
	if toolBase(calls[0].Name) != "psql" {
		t.Fatalf("first command = %s, want psql", calls[0].Name)
	}
	assertArgs(t, calls[0].Args, VerifyDBArgs(connFromConfig(cfg), "prioriza"))
	if toolBase(calls[1].Name) != "pg_dump" {
		t.Fatalf("second command = %s, want pg_dump", calls[1].Name)
	}
	wantDump := filepath.Join(dest, "prioriza_backup_20261228.dump")
	assertArgs(t, calls[1].Args, DumpBackupArgs(connFromConfig(cfg), "prioriza", wantDump))
	if !winops.FileExists(wantDump) {
		t.Fatalf("dump not created: %s", wantDump)
	}
}

func TestBackupDumpFailsWhenDBMissing(t *testing.T) {
	cfg, dest := fakeDumpEnv(t)
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if toolBase(name) == "psql" {
			return winops.Result{Stderr: "does not exist"}, errString("missing")
		}
		t.Fatalf("pg_dump should not run when DB is missing")
		return winops.Result{}, nil
	}}
	err := BackupDump(context.Background(), cfg, DumpBackupInput{
		Conn: connFromConfig(cfg), DBName: "ausente", DestDir: dest,
	}, DumpBackupDeps{Cmd: cmd}, &job.RecordingReporter{})
	if err == nil {
		t.Fatal("expected missing DB to fail")
	}
	if !strings.Contains(err.Error(), "não foi encontrado") {
		t.Fatalf("error = %v", err)
	}
}

func TestBackupSQLCreatesZipWithout7zaAndRemovesSQL(t *testing.T) {
	cfg, dir := fakeSQLEnv(t)
	if err := os.WriteFile(filepath.Join(dir, "backup.log"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "backup.zip"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "BANCO.sql"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := &winops.FakeCommander{Handler: func(name string, args []string, opts winops.Options) (winops.Result, error) {
		if toolBase(name) != "pg_dump" {
			t.Fatalf("unexpected command %s", name)
		}
		if toolBase(name) == "7za" || argsContain(args, "7za.exe") {
			t.Fatal("SQL backup must not call 7za")
		}
		sqlPath := fileFlag(args, "-f")
		if err := os.WriteFile(sqlPath, []byte("-- dump prioriza\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if !envHasPassword(opts.Env, "typed-secret") {
			t.Fatalf("override password missing from env")
		}
		return winops.Result{Stderr: "dumping"}, nil
	}}

	conn := connFromConfig(cfg)
	conn.Password = "typed-secret"
	rep := &job.RecordingReporter{}
	err := BackupSQL(context.Background(), cfg, SQLBackupInput{
		Conn: conn, DBName: "prioriza", BackupDir: dir,
	}, SQLBackupDeps{Cmd: cmd, Now: func() time.Time { return time.Date(2026, 12, 28, 21, 15, 0, 0, time.UTC) }}, rep)
	if err != nil {
		t.Fatalf("BackupSQL: %v", err)
	}

	if winops.FileExists(filepath.Join(dir, "BANCO.sql")) {
		t.Fatal("BANCO.sql should be removed after zip")
	}
	zipPath := filepath.Join(dir, "backup.zip")
	if !winops.FileExists(zipPath) {
		t.Fatal("backup.zip missing")
	}
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 1 || zr.File[0].Name != "BANCO.sql" {
		t.Fatalf("zip contents = %#v", zr.File)
	}
	logData, err := os.ReadFile(filepath.Join(dir, "backup.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(logData), "typed-secret") {
		t.Fatalf("backup.log leaked password:\n%s", logData)
	}
	for _, line := range rep.Logs {
		if strings.Contains(line, "typed-secret") {
			t.Fatalf("reporter leaked password: %s", line)
		}
	}
	calls := cmd.Snapshot()
	if len(calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(calls))
	}
	assertArgs(t, calls[0].Args, SQLDumpArgs(conn, "prioriza", filepath.Join(dir, "BANCO.sql")))
}

func TestBackupSQLFailsWhenFolderMissing(t *testing.T) {
	cfg, _ := fakeSQLEnv(t)
	missing := filepath.Join(t.TempDir(), "missing-backup")
	err := BackupSQL(context.Background(), cfg, SQLBackupInput{
		Conn: connFromConfig(cfg), DBName: "prioriza", BackupDir: missing,
	}, SQLBackupDeps{Cmd: &winops.FakeCommander{}}, &job.RecordingReporter{})
	if err == nil {
		t.Fatal("expected missing SQL backup folder to fail")
	}
	if !strings.Contains(err.Error(), "não encontrada") {
		t.Fatalf("error = %v", err)
	}
}

func TestRestoreStepOrderAndSQLTexts(t *testing.T) {
	cfg, dump := fakeRestoreEnv(t)
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	err := RestoreDump(context.Background(), cfg, RestoreInput{
		Conn: connFromConfig(cfg), DBName: "correcao", DumpPath: dump, ConfirmName: "correcao",
	}, RestoreDeps{Cmd: cmd}, rep)
	if err != nil {
		t.Fatalf("RestoreDump: %v", err)
	}

	calls := cmd.Snapshot()
	wantTools := []string{"psql", "dropdb", "createdb", "pg_restore", "pg_restore", "psql", "psql", "pg_restore"}
	if len(calls) != len(wantTools) {
		t.Fatalf("calls = %d, want %d: %#v", len(calls), len(wantTools), calls)
	}
	for i, tool := range wantTools {
		if toolBase(calls[i].Name) != tool {
			t.Fatalf("call %d = %s, want %s", i, calls[i].Name, tool)
		}
		if argsContain(calls[i].Args, cfg.Postgres.Password) {
			t.Fatalf("password in argv of call %d: %#v", i, calls[i].Args)
		}
		if !envHasPassword(calls[i].Env, cfg.Postgres.Password) {
			t.Fatalf("PGPASSWORD missing on call %d", i)
		}
	}
	if sqlArg(calls[0].Args) != TerminateSQL("correcao") {
		t.Fatalf("terminate SQL = %q", sqlArg(calls[0].Args))
	}
	if !strings.Contains(strings.Join(calls[0].Args, " "), "ON_ERROR_STOP=1") {
		t.Fatal("terminate psql must use ON_ERROR_STOP=1")
	}
	if !containsAll(calls[3].Args, "--section=pre-data", "--no-owner", "--no-privileges", "--role=postgres") {
		t.Fatalf("pre-data args = %#v", calls[3].Args)
	}
	if !containsAll(calls[4].Args, "--section=data", "--disable-triggers") {
		t.Fatalf("data args = %#v", calls[4].Args)
	}
	if sqlArg(calls[5].Args) != AgendaFixSQL() {
		t.Fatalf("agenda SQL = %q", sqlArg(calls[5].Args))
	}
	if sqlArg(calls[6].Args) != OrphanSupplierSQL() {
		t.Fatalf("orphan SQL = %q", sqlArg(calls[6].Args))
	}
	if !containsAll(calls[7].Args, "--section=post-data", "--exit-on-error") {
		t.Fatalf("post-data args = %#v", calls[7].Args)
	}
}

func TestRestoreRefusesWhenTypedNameDiffers(t *testing.T) {
	cfg, dump := fakeRestoreEnv(t)
	cmd := &winops.FakeCommander{}
	err := RestoreDump(context.Background(), cfg, RestoreInput{
		Conn: connFromConfig(cfg), DBName: "correcao", DumpPath: dump, ConfirmName: "prioriza",
	}, RestoreDeps{Cmd: cmd}, &job.RecordingReporter{})
	if err == nil {
		t.Fatal("expected restore to refuse a mismatched confirmation")
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("restore must not run commands after a bad confirmation: %#v", cmd.Snapshot())
	}
}

func TestRestoreShowsLastLogLinesOnFailure(t *testing.T) {
	cfg, dump := fakeRestoreEnv(t)
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if toolBase(name) == "dropdb" {
			return winops.Result{Stderr: "drop failed"}, errString("drop failed")
		}
		return winops.Result{Stdout: "ok"}, nil
	}}
	rep := &job.RecordingReporter{}
	err := RestoreDump(context.Background(), cfg, RestoreInput{
		Conn: connFromConfig(cfg), DBName: "correcao", DumpPath: dump, ConfirmName: "correcao",
	}, RestoreDeps{Cmd: cmd}, rep)
	if err == nil {
		t.Fatal("expected restore failure")
	}
	joined := strings.Join(rep.Logs, "\n")
	if !strings.Contains(joined, "Últimas linhas do log") {
		t.Fatalf("failure should show last log lines:\n%s", joined)
	}
}

func TestPGLogsOmitPasswords(t *testing.T) {
	cfg, dest := fakeDumpEnv(t)
	secret := "senha-digitada"
	conn := connFromConfig(cfg)
	conn.Password = secret
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if toolBase(name) == "pg_dump" {
			_ = os.WriteFile(dumpFileFromArgs(args), []byte("dump"), 0o644)
		}
		return winops.Result{Stdout: "connected with " + secret}, nil
	}}
	rep := &job.RecordingReporter{}
	if err := BackupDump(context.Background(), cfg, DumpBackupInput{
		Conn: conn, DBName: "prioriza", DestDir: dest,
	}, DumpBackupDeps{Cmd: cmd}, rep); err != nil {
		t.Fatal(err)
	}
	for _, line := range rep.Logs {
		if strings.Contains(line, secret) {
			t.Fatalf("log leaked password: %s", line)
		}
	}
}

func fakeDumpEnv(t *testing.T) (config.Config, string) {
	t.Helper()
	bin := fakePGBin(t, "psql", "pg_dump")
	dest := t.TempDir()
	cfg := config.Default()
	cfg.Postgres.Bin = bin
	cfg.Postgres.Host = "127.0.0.1"
	return cfg, dest
}

func fakeSQLEnv(t *testing.T) (config.Config, string) {
	t.Helper()
	bin := fakePGBin(t, "pg_dump")
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Postgres.Bin = bin
	cfg.SQLBackupDir = dir
	return cfg, dir
}

func fakeRestoreEnv(t *testing.T) (config.Config, string) {
	t.Helper()
	bin := fakePGBin(t, "psql", "pg_dump", "pg_restore", "dropdb", "createdb")
	dump := filepath.Join(t.TempDir(), "backup.dump")
	if err := os.WriteFile(dump, []byte("dump"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Postgres.Bin = bin
	return cfg, dump
}

func fakePGBin(t *testing.T, tools ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range tools {
		if err := os.WriteFile(filepath.Join(bin, tool+".exe"), []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func dumpFileFromArgs(args []string) string {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--file=") {
			return strings.TrimPrefix(arg, "--file=")
		}
	}
	return ""
}

func fileFlag(args []string, flag string) string {
	for i, arg := range args {
		if arg == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func envHasPassword(env []string, password string) bool {
	want := "PGPASSWORD=" + password
	for _, item := range env {
		if item == want {
			return true
		}
	}
	return false
}

func argsContain(args []string, value string) bool {
	for _, arg := range args {
		if arg == value || strings.Contains(arg, value) {
			return true
		}
	}
	return false
}

func containsAll(args []string, wants ...string) bool {
	joined := strings.Join(args, " ")
	for _, want := range wants {
		if !strings.Contains(joined, want) {
			return false
		}
	}
	return true
}

func assertArgs(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("args = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("args = %#v, want %#v", got, want)
		}
	}
}
