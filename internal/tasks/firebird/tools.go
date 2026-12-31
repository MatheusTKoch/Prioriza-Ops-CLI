package firebird

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

var dbStemRE = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// Auth is the runtime Firebird login, with prompt overrides applied.
type Auth struct {
	Bin      string
	User     string
	Password string
}

func authFromConfig(cfg config.Config) Auth {
	user := cfg.Firebird.User
	if user == "" {
		user = "SYSDBA"
	}
	return Auth{Bin: cfg.Firebird.Bin, User: user, Password: cfg.Firebird.Password}
}

func mergeAuth(base, override Auth) Auth {
	if override.Bin != "" {
		base.Bin = override.Bin
	}
	if override.User != "" {
		base.User = override.User
	}
	if override.Password != "" {
		base.Password = override.Password
	}
	if base.User == "" {
		base.User = "SYSDBA"
	}
	return base
}

func (a Auth) tool(name string) string {
	return winops.ResolveTool(a.Bin, name)
}

func requireTool(bin, name string) error {
	if bin == "" || !winops.DirExists(bin) {
		return fmt.Errorf("pasta do Firebird não encontrada: %s", bin)
	}
	if !winops.ToolExists(bin, name) {
		return fmt.Errorf("%s.exe não encontrado em %s", name, bin)
	}
	return nil
}

func runFB(ctx context.Context, cmd winops.Commander, r job.Reporter, auth Auth, tool string, args []string) (winops.Result, error) {
	exe := auth.tool(tool)
	r.Log(winops.FormatCmd(exe, args))
	res, err := cmd.Run(ctx, exe, args, winops.Options{})
	if out := winops.RedactSecrets(winops.Combined(res), auth.Password); out != "" {
		r.Log(out)
	}
	return res, err
}

func databaseStem(name string) string {
	name = winops.StripQuotes(name)
	name = filepath.Base(name)
	ext := filepath.Ext(name)
	if strings.EqualFold(ext, ".fdb") {
		return strings.TrimSuffix(name, ext)
	}
	return name
}

func validateStem(stem string) error {
	if !dbStemRE.MatchString(stem) {
		return fmt.Errorf("nome de banco inválido: %q", stem)
	}
	return nil
}

func confirmMatches(typed, expected string) bool {
	return strings.TrimSpace(typed) == strings.TrimSpace(expected)
}
