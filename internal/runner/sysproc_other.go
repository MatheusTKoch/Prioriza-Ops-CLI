//go:build !windows

package runner

import "os/exec"

func configureCmd(cmd *exec.Cmd) {}
