package pg

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

// DumpBackupSteps are the steps of PostgreSQL Backup .dump.
var DumpBackupSteps = []string{
	"Verificar se o banco existe",
	"Gerar backup .dump",
}

// DumpBackupInput is the runtime input for a custom-format dump.
type DumpBackupInput struct {
	Conn    Conn
	DBName  string
	DestDir string
}

// DumpBackupDeps injects command execution and clock.
type DumpBackupDeps struct {
	Cmd winops.Commander
	Now func() time.Time
}

func (d DumpBackupDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d DumpBackupDeps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// DumpFileName returns {db}_backup_YYYYMMDD.dump.
func DumpFileName(db string, now time.Time) string {
	return db + "_backup_" + now.Format("20060102") + ".dump"
}

// DumpBackupArgs returns the pg_dump arguments used by backup.bat.
func DumpBackupArgs(conn Conn, db, dumpPath string) []string {
	conn = conn.withDefaults()
	return []string{
		"--verbose",
		"--format=c",
		"--blobs",
		"--host=" + conn.Host,
		"--port=" + conn.port(),
		"--username=" + conn.User,
		"--file=" + dumpPath,
		db,
	}
}

// VerifyDBArgs returns the psql arguments that check whether the database exists.
func VerifyDBArgs(conn Conn, db string) []string {
	conn = conn.withDefaults()
	return []string{"-h", conn.Host, "-p", conn.port(), "-U", conn.User, "-d", db, "-c", "SELECT 1"}
}

// BackupDump verifies the database and writes a custom-format dump.
func BackupDump(ctx context.Context, cfg config.Config, in DumpBackupInput, deps DumpBackupDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if in.Conn.Bin == "" {
		in.Conn = mergeConn(connFromConfig(cfg), in.Conn)
	} else {
		in.Conn = in.Conn.withDefaults()
	}
	in.DBName = winops.StripQuotes(in.DBName)
	in.DestDir = winops.StripQuotes(in.DestDir)
	if in.DBName == "" {
		in.DBName = cfg.Postgres.BackupDB
	}
	if err := validateDBName(in.DBName); err != nil {
		return err
	}
	if in.DestDir == "" {
		return fmt.Errorf("informe a pasta de destino do dump")
	}
	if !winops.DirExists(in.DestDir) {
		return fmt.Errorf("pasta de destino não encontrada: %s", in.DestDir)
	}
	if err := requireTool(in.Conn.Bin, "psql"); err != nil {
		return err
	}
	if err := requireTool(in.Conn.Bin, "pg_dump"); err != nil {
		return err
	}

	cmd := deps.cmd()
	dumpPath := filepath.Join(in.DestDir, DumpFileName(in.DBName, deps.now()))

	r.BeginStep(0)
	r.Log("[1/2] Verificando se o banco \"" + in.DBName + "\" existe...")
	_, err := runPG(ctx, cmd, r, in.Conn, "psql", VerifyDBArgs(in.Conn, in.DBName))
	if err != nil {
		msg := fmt.Sprintf("banco de dados %q não foi encontrado. Verifique o nome ou as credenciais", in.DBName)
		r.CompleteStep(0, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/2] Iniciando backup do banco " + in.DBName + "...")
	r.Log("Destino: " + dumpPath)
	_, err = runPG(ctx, cmd, r, in.Conn, "pg_dump", DumpBackupArgs(in.Conn, in.DBName, dumpPath))
	if err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("falha no backup dump: %w", err)
	}
	if !winops.FileExists(dumpPath) {
		msg := "arquivo dump não foi criado: " + dumpPath
		r.CompleteStep(1, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	r.Log("Backup concluído: " + dumpPath)
	r.CompleteStep(1, job.StatusOK, dumpPath)
	return nil
}

func mergeConn(base, override Conn) Conn {
	if override.Bin != "" {
		base.Bin = override.Bin
	}
	if override.Host != "" {
		base.Host = override.Host
	}
	if override.Port != 0 {
		base.Port = override.Port
	}
	if override.User != "" {
		base.User = override.User
	}
	if override.Password != "" {
		base.Password = override.Password
	}
	return base.withDefaults()
}
