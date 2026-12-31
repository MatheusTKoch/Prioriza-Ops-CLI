package pg

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"prioriza-ops-cli/assets"
	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestApplyConfigStepOrder(t *testing.T) {
	cfg := fakePGConfig(t)
	states := map[string]string{
		cfg.MonitorService:   winops.StateStopped,
		cfg.Postgres.Service: winops.StateRunning,
	}
	cmd := &winops.FakeCommander{Handler: serviceHandler(states)}
	rep := &job.RecordingReporter{}

	err := ApplyConfig(context.Background(), cfg, ApplyDeps{
		Cmd:   cmd,
		Ports: winops.FakePortChecker{},
		Now:   func() time.Time { return time.Date(2026, 12, 28, 21, 6, 0, 0, time.UTC) },
	}, rep)
	if err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}

	if len(rep.Begins) != 7 {
		t.Fatalf("begin count = %d, want 7: %#v", len(rep.Begins), rep.Begins)
	}
	for i := 0; i < 7; i++ {
		if rep.Begins[i] != i {
			t.Fatalf("begin[%d] = %d, want %d", i, rep.Begins[i], i)
		}
	}
	if len(rep.Completed) != 7 {
		t.Fatalf("completed = %d, want 7", len(rep.Completed))
	}
	for i, step := range rep.Completed {
		if step.Index != i {
			t.Fatalf("complete[%d].Index = %d", i, step.Index)
		}
	}
	if rep.Completed[2].Status != job.StatusSkipped {
		t.Fatalf("step 3 should be skipped when nothing is running, got %s", rep.Completed[2].Status)
	}

	backup := filepath.Join(cfg.Postgres.Data, "backup-prioriza-ops-20261228-210600")
	if !winops.DirExists(backup) {
		t.Fatalf("backup folder missing: %s", backup)
	}
	gotPG, err := os.ReadFile(filepath.Join(cfg.Postgres.Data, assets.PostgreSQLConfName))
	if err != nil {
		t.Fatal(err)
	}
	wantPG, _ := assets.PostgreSQLConf()
	if !bytes.Equal(gotPG, wantPG) {
		t.Fatal("postgresql.conf was not written exactly as embedded")
	}
}

func TestApplyConfigWaitsWhenMonitorRunning(t *testing.T) {
	cfg := fakePGConfig(t)
	states := map[string]string{
		cfg.MonitorService:   winops.StateRunning,
		cfg.Postgres.Service: winops.StateRunning,
	}
	cmd := &winops.FakeCommander{Handler: serviceHandler(states)}
	rep := &job.RecordingReporter{
		ConfirmFn: func(string) error {
			states[cfg.MonitorService] = winops.StateStopped
			return nil
		},
	}

	err := ApplyConfig(context.Background(), cfg, ApplyDeps{
		Cmd:     cmd,
		Ports:   winops.FakePortChecker{},
		Confirm: rep,
	}, rep)
	if err != nil {
		t.Fatalf("ApplyConfig: %v", err)
	}
	if len(rep.Confirms) == 0 {
		t.Fatal("expected wait confirmation while monitor is running")
	}
	if !strings.Contains(rep.Confirms[0], cfg.MonitorService) {
		t.Fatalf("confirm message should name the monitor: %q", rep.Confirms[0])
	}
}

func TestApplyConfigFailsWhenInstallMissing(t *testing.T) {
	cfg := config.Default()
	cfg.Postgres.Bin = filepath.Join(t.TempDir(), "missing-bin")
	cfg.Postgres.Data = filepath.Join(t.TempDir(), "missing-data")
	rep := &job.RecordingReporter{}
	err := ApplyConfig(context.Background(), cfg, ApplyDeps{
		Cmd:   &winops.FakeCommander{},
		Ports: winops.FakePortChecker{},
	}, rep)
	if err == nil {
		t.Fatal("expected missing install to fail")
	}
	if !strings.Contains(err.Error(), "PostgreSQL 17") {
		t.Fatalf("error should mention PostgreSQL 17: %v", err)
	}
}

func TestFirewallCommandSequence(t *testing.T) {
	cfg := config.Default()
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	if err := ApplyFirewall(context.Background(), cfg, FirewallDeps{Cmd: cmd}, rep); err != nil {
		t.Fatalf("ApplyFirewall: %v", err)
	}
	calls := cmd.Snapshot()
	if len(calls) != 2 {
		t.Fatalf("got %d commands, want 2: %#v", len(calls), calls)
	}
	deleteArgs, addArgs := FirewallCommands(5432)
	assertCall(t, calls[0], "netsh", deleteArgs)
	assertCall(t, calls[1], "netsh", addArgs)
}

func fakePGConfig(t *testing.T) config.Config {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	data := filepath.Join(root, "data")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "postgresql.conf"), []byte("old-pg"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "pg_hba.conf"), []byte("old-hba"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Postgres.Bin = bin
	cfg.Postgres.Data = data
	cfg.Postgres.Host = "127.0.0.1"
	return cfg
}

func serviceHandler(states map[string]string) func(string, []string, winops.Options) (winops.Result, error) {
	return func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if name == "sc" && len(args) >= 2 && args[0] == "query" {
			svc := args[1]
			state, ok := states[svc]
			if !ok {
				return winops.Result{Stderr: "service missing"}, errString("missing")
			}
			return winops.Result{Stdout: "SERVICE_NAME: " + svc + "\n        STATE              : 4  " + state}, nil
		}
		if name == "net" && len(args) >= 2 && args[0] == "stop" {
			states[args[1]] = winops.StateStopped
			return winops.Result{Stdout: "stopped"}, nil
		}
		if name == "net" && len(args) >= 2 && args[0] == "start" {
			states[args[1]] = winops.StateRunning
			return winops.Result{Stdout: "started"}, nil
		}
		return winops.Result{}, nil
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func assertCall(t *testing.T, call winops.Call, name string, args []string) {
	t.Helper()
	if call.Name != name {
		t.Fatalf("command = %q, want %q", call.Name, name)
	}
	if len(call.Args) != len(args) {
		t.Fatalf("args = %#v, want %#v", call.Args, args)
	}
	for i := range args {
		if call.Args[i] != args[i] {
			t.Fatalf("args = %#v, want %#v", call.Args, args)
		}
	}
}
