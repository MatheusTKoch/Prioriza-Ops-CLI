//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func restartProcess(exe string, args []string) error {
	cmd := exec.Command(exe, restartCommandArgs(args)...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Env = environWithoutElevationMarker(os.Environ())
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.ExitCode())
		}
		return fmt.Errorf("reiniciar após atualização: %w", err)
	}
	os.Exit(0)
	return nil
}
