package runner

import (
	"os"
	"runtime"
	"sync"
)

// ElevationAttemptedEnv is set on a relaunched child so it does not request elevation again.
const ElevationAttemptedEnv = "PRIORIZA_OPS_ELEVATION_ATTEMPTED"

// ElevationResult tells main whether the current process should keep running.
type ElevationResult int

const (
	// ElevationContinue means this process should load config and open the TUI.
	ElevationContinue ElevationResult = iota
	// ElevationExit means a successful elevated relaunch started and this process must exit.
	ElevationExit
)

type elevationDeps struct {
	GOOS       string
	IsAdmin    func() bool
	Args       []string
	Executable func() (string, error)
	Getenv     func(string) string
	Setenv     func(string, string) error
	Unsetenv   func(string) error
	Relaunch   func(exe string, args []string) error
}

var (
	elevationMu        sync.Mutex
	elevationAttempted bool
)

// EnsureElevated requests Administrator on Windows when the process is not elevated.
// Linux never tries to elevate. A successful relaunch returns ElevationExit so the
// original process can leave without opening a second TUI.
func EnsureElevated() ElevationResult {
	return ensureElevated(elevationDeps{
		GOOS:       runtime.GOOS,
		IsAdmin:    IsAdmin,
		Args:       os.Args,
		Executable: os.Executable,
		Getenv:     os.Getenv,
		Setenv:     os.Setenv,
		Unsetenv:   os.Unsetenv,
		Relaunch:   relaunchElevated,
	})
}

func ensureElevated(deps elevationDeps) ElevationResult {
	if deps.GOOS != "windows" {
		return ElevationContinue
	}
	if deps.IsAdmin != nil && deps.IsAdmin() {
		return ElevationContinue
	}
	if elevationAlreadyAttempted(deps) {
		return ElevationContinue
	}

	markElevationAttempted()
	if deps.Setenv != nil {
		_ = deps.Setenv(ElevationAttemptedEnv, "1")
	}

	exe, args, err := elevationTarget(deps)
	if err != nil || deps.Relaunch == nil {
		clearElevationMarker(deps)
		return ElevationContinue
	}
	if err := deps.Relaunch(exe, args); err != nil {
		// User declined UAC or the relaunch failed: keep this process unelevated.
		clearElevationMarker(deps)
		return ElevationContinue
	}
	return ElevationExit
}

func elevationAlreadyAttempted(deps elevationDeps) bool {
	elevationMu.Lock()
	attempted := elevationAttempted
	elevationMu.Unlock()
	if attempted {
		return true
	}
	if deps.Getenv != nil && deps.Getenv(ElevationAttemptedEnv) != "" {
		return true
	}
	return false
}

func markElevationAttempted() {
	elevationMu.Lock()
	elevationAttempted = true
	elevationMu.Unlock()
}

func clearElevationMarker(deps elevationDeps) {
	if deps.Unsetenv != nil {
		_ = deps.Unsetenv(ElevationAttemptedEnv)
	}
}

func elevationTarget(deps elevationDeps) (string, []string, error) {
	executable := deps.Executable
	if executable == nil {
		executable = os.Executable
	}
	exe, err := executable()
	if err != nil {
		return "", nil, err
	}
	args := deps.Args
	if len(args) > 1 {
		return exe, append([]string{}, args[1:]...), nil
	}
	return exe, nil, nil
}

func resetElevationForTest() {
	elevationMu.Lock()
	elevationAttempted = false
	elevationMu.Unlock()
}
