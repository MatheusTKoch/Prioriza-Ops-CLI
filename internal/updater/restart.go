package updater

// RestartProcess starts the updated executable after the current TUI has released
// the terminal. The new process runs main() again, so Windows elevation is
// requested at startup. The elevation-attempt marker is cleared so a restart is
// not treated as a relaunch loop.
//
// On Linux the current process is replaced with syscall.Exec.
// On Windows the child is started, waited on, and its exit code is propagated.
func RestartProcess(exe string, args []string) error {
	return restartProcess(exe, args)
}
