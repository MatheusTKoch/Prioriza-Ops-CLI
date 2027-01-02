//go:build windows

package runner

import (
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func relaunchElevated(exe string, args []string) error {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}

	var params *uint16
	if joined := joinWindowsArgs(args); joined != "" {
		params, err = windows.UTF16PtrFromString(joined)
		if err != nil {
			return err
		}
	}

	var cwdPtr *uint16
	if cwd, err := os.Getwd(); err == nil && cwd != "" {
		cwdPtr, err = windows.UTF16PtrFromString(cwd)
		if err != nil {
			return err
		}
	}

	return windows.ShellExecute(0, verb, file, params, cwdPtr, windows.SW_SHOWNORMAL)
}

func joinWindowsArgs(args []string) string {
	if len(args) == 0 {
		return ""
	}
	escaped := make([]string, len(args))
	for i, arg := range args {
		escaped[i] = syscall.EscapeArg(arg)
	}
	return strings.Join(escaped, " ")
}
