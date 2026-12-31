//go:build !windows

package runner

import "os"

func isAdminOS() bool {
	return os.Geteuid() == 0
}
