package monitor

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestInstallStopDeleteInstallStartSequence(t *testing.T) {
	folder := t.TempDir()
	installer := filepath.Join(folder, "monitor_de_apps.exe")
	if err := os.WriteFile(installer, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}

	present := map[string]bool{
		"gen_monitor_apps":      true,
		"prioriza_monitor_apps": true,
	}
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if name == "sc" && len(args) >= 2 && args[0] == "query" {
			if present[args[1]] {
				return winops.Result{Stdout: "STATE : 4  RUNNING"}, nil
			}
			return winops.Result{}, errString("missing")
		}
		if name == "sc" && len(args) >= 2 && args[0] == "delete" {
			present[args[1]] = false
		}
		return winops.Result{}, nil
	}}

	cfg := config.Default()
	rep := &job.RecordingReporter{}
	if err := Install(context.Background(), cfg, `"`+folder+`"`, InstallDeps{Cmd: cmd}, rep); err != nil {
		t.Fatalf("Install: %v", err)
	}

	calls := cmd.Snapshot()
	want := []winops.Call{
		{Name: "sc", Args: []string{"query", "gen_monitor_apps"}},
		{Name: "sc", Args: []string{"stop", "gen_monitor_apps"}},
		{Name: "sc", Args: []string{"delete", "gen_monitor_apps"}},
		{Name: "sc", Args: []string{"query", "prioriza_monitor_apps"}},
		{Name: "sc", Args: []string{"stop", "prioriza_monitor_apps"}},
		{Name: "sc", Args: []string{"delete", "prioriza_monitor_apps"}},
		{Name: installer, Args: []string{"/VERYSILENT", "/INSTALL"}, Dir: folder},
		{Name: "net", Args: []string{"start", "prioriza_monitor_apps"}},
	}
	if len(calls) != len(want) {
		t.Fatalf("got %d calls, want %d: %#v", len(calls), len(want), calls)
	}
	for i := range want {
		if calls[i].Name != want[i].Name || calls[i].Dir != want[i].Dir {
			t.Fatalf("call %d = %+v, want %+v", i, calls[i], want[i])
		}
		if len(calls[i].Args) != len(want[i].Args) {
			t.Fatalf("call %d args = %#v, want %#v", i, calls[i].Args, want[i].Args)
		}
		for j := range want[i].Args {
			if calls[i].Args[j] != want[i].Args[j] {
				t.Fatalf("call %d args = %#v, want %#v", i, calls[i].Args, want[i].Args)
			}
		}
	}
}

func TestResolveFolderStripsQuotesAndDefault(t *testing.T) {
	want := winops.CleanPath(`C:\Prioriza\exe`)
	if got := ResolveFolder(`"C:\Prioriza\exe"`, `C:\Other`); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	if got := ResolveFolder("  ", `C:\Prioriza\exe`); got != want {
		t.Fatalf("default = %q, want %q", got, want)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
