package windows

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestOptimizeSevenStepNamesAndOrder(t *testing.T) {
	userTemp := t.TempDir()
	winTemp := t.TempDir()
	if err := os.WriteFile(filepath.Join(userTemp, "a.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(winTemp, "b.tmp"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if name == "net" && len(args) > 0 && args[0] == "stop" {
			return winops.Result{}, errString("ignored stop")
		}
		return winops.Result{}, nil
	}}
	rep := &job.RecordingReporter{}
	err := Optimize(context.Background(), OptimizeDeps{
		Cmd:         cmd,
		UserTemp:    userTemp,
		WindowsTemp: winTemp,
		Now:         func() time.Time { return time.Date(2026, 12, 28, 21, 6, 7, 0, time.Local) },
	}, rep)
	if err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if len(OptimizeSteps) != 7 {
		t.Fatalf("OptimizeSteps = %d, want 7", len(OptimizeSteps))
	}
	if len(rep.Begins) != 7 {
		t.Fatalf("begins = %#v", rep.Begins)
	}
	for i := 0; i < 7; i++ {
		if rep.Begins[i] != i {
			t.Fatalf("step order begins[%d] = %d", i, rep.Begins[i])
		}
		if rep.Completed[i].Index != i || rep.Completed[i].Status != job.StatusOK {
			t.Fatalf("complete[%d] = %+v", i, rep.Completed[i])
		}
	}

	calls := cmd.Snapshot()
	if len(calls) < 10 {
		t.Fatalf("expected optimize commands, got %#v", calls)
	}
	if calls[0].Name != "net" || calls[0].Args[1] != "wuauserv" {
		t.Fatalf("first command should stop wuauserv: %+v", calls[0])
	}
	last := calls[len(calls)-1]
	if last.Name != "w32tm" || last.Args[0] != "/resync" {
		t.Fatalf("last command should resync time: %+v", last)
	}
	if winops.FileExists(filepath.Join(userTemp, "a.tmp")) || winops.FileExists(filepath.Join(winTemp, "b.tmp")) {
		t.Fatal("temp files should have been removed")
	}
}

func TestCleanTempContinuesWhenFileInUse(t *testing.T) {
	dir := t.TempDir()
	okFile := filepath.Join(dir, "ok.tmp")
	if err := os.WriteFile(okFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep := &job.RecordingReporter{}
	removed, failed := cleanTempFiles(dir, rep)
	if removed != 1 || failed != 0 {
		t.Fatalf("removed=%d failed=%d", removed, failed)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
