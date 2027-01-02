//go:build !windows

package updater

import (
	"fmt"
	"os"
	"syscall"
)

func restartProcess(exe string, args []string) error {
	if err := syscall.Exec(exe, restartArgv(exe, args), environWithoutElevationMarker(os.Environ())); err != nil {
		return fmt.Errorf("reiniciar após atualização: %w", err)
	}
	return nil
}
