//go:build windows

package cleanup

import (
	"context"
	"fmt"
	"strings"

	"prioriza-ops-cli/internal/winops"
)

type osRecycler struct {
	cmd winops.Commander
}

func (r osRecycler) Recycle(path string) error {
	cmd := r.cmd
	if cmd == nil {
		cmd = winops.OSCommander{}
	}
	script := "Add-Type -AssemblyName Microsoft.VisualBasic; [Microsoft.VisualBasic.FileIO.FileSystem]::DeleteFile(" + psSingleQuote(path) + ", 'OnlyErrorDialogs', 'SendToRecycleBin')"
	res, err := cmd.Run(context.Background(), "powershell", []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script}, winops.Options{})
	if err != nil {
		if out := winops.Combined(res); out != "" {
			return fmt.Errorf("%w: %s", err, out)
		}
		return err
	}
	return nil
}

type osCompanyReader struct {
	cmd winops.Commander
}

func (c osCompanyReader) CompanyName(path string) (string, error) {
	cmd := c.cmd
	if cmd == nil {
		cmd = winops.OSCommander{}
	}
	script := "(Get-Item -LiteralPath " + psSingleQuote(path) + ").VersionInfo.CompanyName"
	res, err := cmd.Run(context.Background(), "powershell", []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script}, winops.Options{})
	if err != nil {
		if out := winops.Combined(res); out != "" {
			return "", fmt.Errorf("%w: %s", err, out)
		}
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
