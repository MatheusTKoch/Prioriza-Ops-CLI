package pg

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const sqlDumpName = "BANCO.sql"

// SQLBackupSteps are the steps of PostgreSQL Backup .sql + .zip.
var SQLBackupSteps = []string{
	"Preparar pasta de backup",
	"Gerar BANCO.sql",
	"Compactar backup.zip",
	"Remover BANCO.sql",
}

// SQLBackupInput is the runtime input for the plain SQL backup.
type SQLBackupInput struct {
	Conn      Conn
	DBName    string
	BackupDir string
}

// SQLBackupDeps injects command execution and clock.
type SQLBackupDeps struct {
	Cmd winops.Commander
	Now func() time.Time
}

func (d SQLBackupDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d SQLBackupDeps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// SQLDumpArgs returns the pg_dump arguments used by script_pg.bat, writing BANCO.sql.
func SQLDumpArgs(conn Conn, db, sqlPath string) []string {
	conn = conn.withDefaults()
	return []string{
		"-h", conn.Host,
		"-p", conn.port(),
		"-U", conn.User,
		"-F", "p",
		"-d", db,
		"-f", sqlPath,
	}
}

// BackupSQL writes BANCO.sql, zips it with archive/zip and removes the SQL file.
func BackupSQL(ctx context.Context, cfg config.Config, in SQLBackupInput, deps SQLBackupDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if in.Conn.Bin == "" {
		in.Conn = mergeConn(connFromConfig(cfg), in.Conn)
	} else {
		in.Conn = in.Conn.withDefaults()
	}
	in.DBName = winops.StripQuotes(in.DBName)
	in.BackupDir = winops.StripQuotes(in.BackupDir)
	if in.DBName == "" {
		in.DBName = cfg.Postgres.BackupDB
	}
	if in.BackupDir == "" {
		in.BackupDir = cfg.SQLBackupDir
	}
	if err := validateDBName(in.DBName); err != nil {
		return err
	}
	if err := requireTool(in.Conn.Bin, "pg_dump"); err != nil {
		return err
	}

	sqlPath := filepath.Join(in.BackupDir, sqlDumpName)
	zipPath := filepath.Join(in.BackupDir, "backup.zip")
	logPath := filepath.Join(in.BackupDir, "backup.log")

	r.BeginStep(0)
	r.Log("[1/4] Preparando pasta " + in.BackupDir + "...")
	if !winops.DirExists(in.BackupDir) {
		msg := "pasta de backup SQL não encontrada: " + in.BackupDir
		r.CompleteStep(0, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	removeIfExists(filepath.Join(in.BackupDir, "backup.log"))
	removeIfExists(zipPath)
	removeIfExists(sqlPath)
	appendSQLLog(logPath, "Iniciando backup do banco de dados "+in.DBName+"...")
	r.CompleteStep(0, job.StatusOK, in.BackupDir)

	r.BeginStep(1)
	r.Log("[2/4] Gerando " + sqlDumpName + " do banco " + in.DBName + "...")
	res, err := runPG(ctx, deps.cmd(), r, in.Conn, "pg_dump", SQLDumpArgs(in.Conn, in.DBName, sqlPath))
	if out := winops.RedactSecrets(winops.Combined(res), in.Conn.Password); out != "" {
		appendSQLLog(logPath, out)
	}
	if err != nil || !winops.FileExists(sqlPath) {
		appendSQLLog(logPath, "ERRO: Falha ao criar o arquivo de backup SQL.")
		msg := "falha ao criar o arquivo de backup SQL"
		if err != nil {
			msg = msg + ": " + err.Error()
		}
		r.CompleteStep(1, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	appendSQLLog(logPath, "Backup SQL criado com sucesso. Comprimindo...")
	r.CompleteStep(1, job.StatusOK, sqlPath)

	r.BeginStep(2)
	r.Log("[3/4] Compactando backup.zip com archive/zip...")
	if err := zipSingleFile(sqlPath, zipPath); err != nil {
		appendSQLLog(logPath, "ERRO: falha ao compactar backup.zip: "+err.Error())
		r.CompleteStep(2, job.StatusError, err.Error())
		return fmt.Errorf("compactar backup.zip: %w", err)
	}
	if !winops.FileExists(zipPath) {
		msg := "backup.zip não foi criado"
		r.CompleteStep(2, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	r.CompleteStep(2, job.StatusOK, zipPath)

	r.BeginStep(3)
	r.Log("[4/4] Removendo " + sqlDumpName + "...")
	if err := os.Remove(sqlPath); err != nil && !os.IsNotExist(err) {
		r.CompleteStep(3, job.StatusError, err.Error())
		return fmt.Errorf("remover %s: %w", sqlDumpName, err)
	}
	stamp := deps.now().Format("02/01/2006_15:04")
	appendSQLLog(logPath, "BACKUP FINALIZADO "+stamp)
	r.Log("Backup SQL compactado em: " + zipPath)
	r.CompleteStep(3, job.StatusOK, zipPath)
	return nil
}

func zipSingleFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	zw := zip.NewWriter(out)
	w, err := zw.Create(filepath.Base(src))
	if err != nil {
		_ = zw.Close()
		return err
	}
	if _, err := io.Copy(w, in); err != nil {
		_ = zw.Close()
		return err
	}
	return zw.Close()
}

func appendSQLLog(path, line string) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintln(f, line)
}

func removeIfExists(path string) {
	_ = os.Remove(path)
}
