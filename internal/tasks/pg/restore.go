package pg

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const (
	sqlTerminate = "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = %s AND pid <> pg_backend_pid();"
	sqlAgendaFix = "UPDATE agenda SET usuario_emp_id = usuario_id, usuario_id = usuario_emp_id WHERE NOT EXISTS (SELECT 1 FROM usuario u WHERE u.usuario_id = agenda.usuario_emp_id AND u.empresa_id = agenda.usuario_id) AND EXISTS (SELECT 1 FROM usuario u WHERE u.usuario_id = agenda.usuario_id AND u.empresa_id = agenda.usuario_emp_id);"
	sqlOrphanFK  = "DELETE FROM produto_fornecedor pf WHERE NOT EXISTS (SELECT 1 FROM entidade e WHERE e.entidade_id = pf.fornecedor_id AND e.empresa_id = pf.fornecedor_emp_id) AND pf.fornecedor_id IS NOT NULL;"
)

// RestoreSteps are the restore steps, including the legacy data fixes.
var RestoreSteps = []string{
	"Encerrar conexões ativas",
	"Recriar banco (drop + create)",
	"Restaurar estrutura (pre-data)",
	"Restaurar dados (data)",
	"Ajuste de dados legados (agenda/usuario)",
	"Limpar fornecedores órfãos",
	"Restaurar índices e constraints (post-data)",
}

// RestoreInput is the runtime input for a destructive dump restore.
type RestoreInput struct {
	Conn        Conn
	DBName      string
	DumpPath    string
	ConfirmName string
}

// RestoreDeps injects command execution.
type RestoreDeps struct {
	Cmd winops.Commander
}

func (d RestoreDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// TerminateSQL returns the backend termination statement for db.
func TerminateSQL(db string) string {
	return fmt.Sprintf(sqlTerminate, quoteLiteral(db))
}

// AgendaFixSQL is the legacy agenda/usuario swap from restaurar.bat.
func AgendaFixSQL() string { return sqlAgendaFix }

// OrphanSupplierSQL is the produto_fornecedor cleanup from restaurar.bat.
func OrphanSupplierSQL() string { return sqlOrphanFK }

// RestoreDump recreates db from a custom-format dump. ConfirmName must match DBName.
func RestoreDump(ctx context.Context, cfg config.Config, in RestoreInput, deps RestoreDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if in.Conn.Bin == "" {
		in.Conn = mergeConn(connFromConfig(cfg), in.Conn)
	} else {
		in.Conn = in.Conn.withDefaults()
	}
	in.DBName = winops.StripQuotes(in.DBName)
	in.DumpPath = winops.StripQuotes(in.DumpPath)
	in.ConfirmName = strings.TrimSpace(in.ConfirmName)
	if in.DBName == "" {
		in.DBName = cfg.Postgres.RestoreDB
	}
	if err := validateDBName(in.DBName); err != nil {
		return err
	}
	if in.ConfirmName != in.DBName {
		return fmt.Errorf("confirmação recusada: digite exatamente o nome do banco de destino %q", in.DBName)
	}
	if in.DumpPath == "" {
		return fmt.Errorf("informe o arquivo dump")
	}
	if !winops.FileExists(in.DumpPath) {
		return fmt.Errorf("arquivo dump não encontrado: %s", in.DumpPath)
	}
	for _, tool := range []string{"pg_restore", "psql", "dropdb", "createdb"} {
		if err := requireTool(in.Conn.Bin, tool); err != nil {
			return err
		}
	}

	cmd := deps.cmd()
	var logLines []string
	logf := func(line string) {
		logLines = append(logLines, line)
		r.Log(line)
	}
	fail := func(step int, err error) error {
		r.CompleteStep(step, job.StatusError, err.Error())
		logf("Falha na restauração. Últimas linhas do log:")
		for _, line := range tailLines(logLines, 25) {
			r.Log(line)
		}
		return err
	}

	logf("Início restauração DB=" + in.DBName + " DUMP=" + filepath.Base(in.DumpPath))

	r.BeginStep(0)
	logf("[1/5] Encerrando conexões ativas em \"" + in.DBName + "\"...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "psql", psqlSQLArgs(in.Conn, "postgres", TerminateSQL(in.DBName))); err != nil {
		return fail(0, fmt.Errorf("erro ao encerrar conexões: %w", err))
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	logf("[2/5] Recriando banco \"" + in.DBName + "\" (drop + create)...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "dropdb", dropDBArgs(in.Conn, in.DBName)); err != nil {
		return fail(1, fmt.Errorf("dropdb: %w", err))
	}
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "createdb", createDBArgs(in.Conn, in.DBName)); err != nil {
		return fail(1, fmt.Errorf("createdb: %w", err))
	}
	r.CompleteStep(1, job.StatusOK, "")

	r.BeginStep(2)
	logf("[3/5] Restaurando estrutura (pre-data)...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "pg_restore", restoreArgs(in.Conn, in.DBName, in.DumpPath, "pre-data", false, false)); err != nil {
		return fail(2, fmt.Errorf("pg_restore pre-data: %w", err))
	}
	r.CompleteStep(2, job.StatusOK, "")

	r.BeginStep(3)
	logf("[4/5] Restaurando dados (data)...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "pg_restore", restoreArgs(in.Conn, in.DBName, in.DumpPath, "data", true, false)); err != nil {
		return fail(3, fmt.Errorf("pg_restore data: %w", err))
	}
	r.CompleteStep(3, job.StatusOK, "")

	r.BeginStep(4)
	logf("[4b/5] Ajuste de dados legados (agenda/usuario) antes das FKs...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "psql", psqlSQLArgs(in.Conn, in.DBName, sqlAgendaFix)); err != nil {
		return fail(4, fmt.Errorf("ajuste agenda: %w", err))
	}
	r.CompleteStep(4, job.StatusOK, "")

	r.BeginStep(5)
	logf("[4c/5] Limpando fornecedores órfãos na produto_fornecedor...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "psql", psqlSQLArgs(in.Conn, in.DBName, sqlOrphanFK)); err != nil {
		return fail(5, fmt.Errorf("limpeza produto_fornecedor: %w", err))
	}
	r.CompleteStep(5, job.StatusOK, "")

	r.BeginStep(6)
	logf("[5/5] Restaurando índices, constraints e demais objetos (post-data)...")
	if _, err := runPG(ctx, cmd, reporterFunc(logf, r), in.Conn, "pg_restore", restoreArgs(in.Conn, in.DBName, in.DumpPath, "post-data", false, true)); err != nil {
		return fail(6, fmt.Errorf("pg_restore post-data: %w", err))
	}
	r.CompleteStep(6, job.StatusOK, "")
	logf("Restauração concluída sem erros. Banco \"" + in.DBName + "\" pronto para uso.")
	return nil
}

func psqlSQLArgs(conn Conn, db, sql string) []string {
	conn = conn.withDefaults()
	return []string{"-h", conn.Host, "-p", conn.port(), "-U", conn.User, "-d", db, "-v", "ON_ERROR_STOP=1", "-c", sql}
}

func dropDBArgs(conn Conn, db string) []string {
	conn = conn.withDefaults()
	return []string{"-h", conn.Host, "-p", conn.port(), "-U", conn.User, "--if-exists", db}
}

func createDBArgs(conn Conn, db string) []string {
	conn = conn.withDefaults()
	return []string{"-h", conn.Host, "-p", conn.port(), "-U", conn.User, "-O", conn.User, "-E", "UTF8", db}
}

func restoreArgs(conn Conn, db, dump, section string, disableTriggers, exitOnError bool) []string {
	conn = conn.withDefaults()
	args := []string{
		"-h", conn.Host, "-p", conn.port(), "-U", conn.User, "-d", db,
		"--no-owner", "--no-privileges", "--role=" + conn.User,
		"--section=" + section,
	}
	if disableTriggers {
		args = append(args, "--disable-triggers")
	}
	if exitOnError {
		args = append(args, "--exit-on-error")
	}
	args = append(args, "--verbose", dump)
	return args
}

func tailLines(lines []string, n int) []string {
	if len(lines) <= n {
		return lines
	}
	return lines[len(lines)-n:]
}

type funcReporter struct {
	log   func(string)
	inner job.Reporter
}

func reporterFunc(log func(string), inner job.Reporter) job.Reporter {
	return funcReporter{log: log, inner: inner}
}

func (f funcReporter) Log(line string) { f.log(line) }
func (f funcReporter) BeginStep(index int) {
	if f.inner != nil {
		f.inner.BeginStep(index)
	}
}
func (f funcReporter) CompleteStep(index int, status job.Status, detail string) {
	if f.inner != nil {
		f.inner.CompleteStep(index, status, detail)
	}
}
