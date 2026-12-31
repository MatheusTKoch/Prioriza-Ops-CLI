package pg

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

var dbNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Conn is the runtime PostgreSQL connection, with prompt overrides applied.
type Conn struct {
	Bin      string
	Host     string
	Port     int
	User     string
	Password string
}

func connFromConfig(cfg config.Config) Conn {
	port := cfg.Postgres.Port
	if port == 0 {
		port = 5432
	}
	host := cfg.Postgres.Host
	if host == "" {
		host = "localhost"
	}
	user := cfg.Postgres.User
	if user == "" {
		user = "postgres"
	}
	return Conn{
		Bin:      cfg.Postgres.Bin,
		Host:     host,
		Port:     port,
		User:     user,
		Password: cfg.Postgres.Password,
	}
}

func (c Conn) withDefaults() Conn {
	if c.Host == "" {
		c.Host = "localhost"
	}
	if c.Port == 0 {
		c.Port = 5432
	}
	if c.User == "" {
		c.User = "postgres"
	}
	return c
}

func (c Conn) port() string {
	return strconv.Itoa(c.Port)
}

func (c Conn) tool(name string) string {
	return winops.ResolveTool(c.Bin, name)
}

func (c Conn) env() []string {
	return winops.EnvironWith("PGPASSWORD=" + c.Password)
}

func (c Conn) opts() winops.Options {
	return winops.Options{Env: c.env()}
}

func validateDBName(name string) error {
	if !dbNameRE.MatchString(name) {
		return fmt.Errorf("nome de banco inválido: %q", name)
	}
	return nil
}

func quoteLiteral(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

func requireTool(bin, name string) error {
	if bin == "" || !winops.DirExists(bin) {
		return fmt.Errorf("pasta bin do PostgreSQL não encontrada: %s", bin)
	}
	if !winops.ToolExists(bin, name) {
		return fmt.Errorf("%s.exe não encontrado em %s", name, bin)
	}
	return nil
}

func runPG(ctx context.Context, cmd winops.Commander, r job.Reporter, conn Conn, tool string, args []string, secrets ...string) (winops.Result, error) {
	exe := conn.tool(tool)
	r.Log(winops.FormatCmd(exe, args))
	res, err := cmd.Run(ctx, exe, args, conn.opts())
	if out := winops.RedactSecrets(winops.Combined(res), append(secrets, conn.Password)...); out != "" {
		r.Log(out)
	}
	return res, err
}

func sqlArg(args []string) string {
	for i, arg := range args {
		if arg == "-c" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func toolBase(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(strings.ToLower(base), ".exe")
}
