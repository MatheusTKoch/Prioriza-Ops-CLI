package runner

import (
	"errors"
	"os"
	"runtime"
	"testing"
)

type fakeElevation struct {
	goos       string
	admin      bool
	env        map[string]string
	exe        string
	args       []string
	relaunch   error
	relaunched int
	gotExe     string
	gotArgs    []string
}

func (f *fakeElevation) deps() elevationDeps {
	if f.env == nil {
		f.env = map[string]string{}
	}
	if f.exe == "" {
		f.exe = `C:\Prioriza\prioriza-ops.exe`
	}
	return elevationDeps{
		GOOS:    f.goos,
		IsAdmin: func() bool { return f.admin },
		Args:    f.args,
		Executable: func() (string, error) {
			return f.exe, nil
		},
		Getenv: func(key string) string {
			return f.env[key]
		},
		Setenv: func(key, value string) error {
			f.env[key] = value
			return nil
		},
		Unsetenv: func(key string) error {
			delete(f.env, key)
			return nil
		},
		Relaunch: func(exe string, args []string) error {
			f.relaunched++
			f.gotExe = exe
			f.gotArgs = append([]string{}, args...)
			return f.relaunch
		},
	}
}

func TestEnsureElevatedAlreadyAdminDoesNotRelaunch(t *testing.T) {
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)

	fake := &fakeElevation{goos: "windows", admin: true, args: []string{"prioriza-ops.exe", "--flag"}}
	if got := ensureElevated(fake.deps()); got != ElevationContinue {
		t.Fatalf("result = %v, want continue", got)
	}
	if fake.relaunched != 0 {
		t.Fatal("already-admin process must not relaunch")
	}
}

func TestEnsureElevatedRelaunchSuccessSignalsExit(t *testing.T) {
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)

	fake := &fakeElevation{
		goos: "windows",
		args: []string{"prioriza-ops.exe", "--flag", "valor com espaço"},
	}
	if got := ensureElevated(fake.deps()); got != ElevationExit {
		t.Fatalf("result = %v, want exit after successful relaunch", got)
	}
	if fake.relaunched != 1 {
		t.Fatalf("relaunched = %d, want 1", fake.relaunched)
	}
	if fake.gotExe != fake.exe {
		t.Fatalf("exe = %q, want %q", fake.gotExe, fake.exe)
	}
	if len(fake.gotArgs) != 2 || fake.gotArgs[0] != "--flag" || fake.gotArgs[1] != "valor com espaço" {
		t.Fatalf("args = %v, want preserved original arguments", fake.gotArgs)
	}
	if fake.env[ElevationAttemptedEnv] != "1" {
		t.Fatal("successful relaunch must mark the child so it does not loop")
	}
}

func TestEnsureElevatedRelaunchDeclinedContinues(t *testing.T) {
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)

	fake := &fakeElevation{
		goos:     "windows",
		args:     []string{"prioriza-ops.exe"},
		relaunch: errors.New("cancelled"),
	}
	if got := ensureElevated(fake.deps()); got != ElevationContinue {
		t.Fatalf("result = %v, want continue after declined relaunch", got)
	}
	if fake.relaunched != 1 {
		t.Fatalf("relaunched = %d, want 1", fake.relaunched)
	}
	if fake.env[ElevationAttemptedEnv] != "" {
		t.Fatal("declined relaunch must clear the child marker so a later restart can elevate")
	}

	if got := ensureElevated(fake.deps()); got != ElevationContinue {
		t.Fatalf("second result = %v, want continue", got)
	}
	if fake.relaunched != 1 {
		t.Fatal("original process must not retry elevation after the user declines")
	}
}

func TestEnsureElevatedLinuxNoOp(t *testing.T) {
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)

	fake := &fakeElevation{goos: "linux", admin: false, args: []string{"prioriza-ops"}}
	if got := ensureElevated(fake.deps()); got != ElevationContinue {
		t.Fatalf("result = %v, want continue", got)
	}
	if fake.relaunched != 0 {
		t.Fatal("Linux must not try to elevate")
	}

	if runtime.GOOS != "windows" {
		if got := EnsureElevated(); got != ElevationContinue {
			t.Fatalf("EnsureElevated on %s = %v, want continue", runtime.GOOS, got)
		}
	}
}

func TestEnsureElevatedLoopPreventionFromChildMarker(t *testing.T) {
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)

	fake := &fakeElevation{
		goos: "windows",
		env:  map[string]string{ElevationAttemptedEnv: "1"},
		args: []string{"prioriza-ops.exe"},
	}
	if got := ensureElevated(fake.deps()); got != ElevationContinue {
		t.Fatalf("result = %v, want continue", got)
	}
	if fake.relaunched != 0 {
		t.Fatal("relaunched child that is still not admin must not request elevation again")
	}
}

func TestEnsureElevatedPublicLinuxDoesNotSetMarker(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Linux no-op is covered by the injected GOOS=linux case on Windows")
	}
	resetElevationForTest()
	t.Cleanup(resetElevationForTest)
	t.Cleanup(func() { _ = os.Unsetenv(ElevationAttemptedEnv) })

	if got := EnsureElevated(); got != ElevationContinue {
		t.Fatalf("EnsureElevated = %v, want continue", got)
	}
	if os.Getenv(ElevationAttemptedEnv) != "" {
		t.Fatal("Linux startup must not set the elevation marker")
	}
}
