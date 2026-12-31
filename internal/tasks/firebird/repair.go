package firebird

import (
	"context"
	"fmt"
	"path/filepath"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const adjustedBackupName = "BANCO_AJUSTADO.FBK"

// RepairSteps are the steps of Firebird Reparar e Backup.
var RepairSteps = []string{
	"Validar banco com gfix -full",
	"Reparar com gfix -mend",
	"Backup BANCO_AJUSTADO.FBK",
}

// RepairInput is the runtime input for the destructive Firebird repair.
type RepairInput struct {
	Auth        Auth
	Database    string
	ConfirmName string
}

// RepairDeps injects command execution.
type RepairDeps struct {
	Cmd winops.Commander
}

func (d RepairDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// DefaultDatabasePath joins the configured data dir and database file.
func DefaultDatabasePath(cfg config.Config) string {
	return filepath.Join(cfg.Firebird.DataDir, cfg.Firebird.Database)
}

// RepairValidateArgs returns gfix -v -full arguments.
func RepairValidateArgs(auth Auth, db string) []string {
	return []string{"-v", "-full", "-USER", auth.User, "-PASS", auth.Password, db}
}

// RepairMendArgs returns gfix -mend arguments.
func RepairMendArgs(auth Auth, db string) []string {
	return []string{"-mend", "-USER", auth.User, "-PASS", auth.Password, db}
}

// RepairBackupArgs returns gbak backup arguments for BANCO_AJUSTADO.FBK.
func RepairBackupArgs(auth Auth, db, out string) []string {
	return []string{"-b", "-v", "-user", auth.User, "-pass", auth.Password, db, out}
}

// Repair runs gfix -full, then gfix -mend only after ConfirmName matches, then gbak.
func Repair(ctx context.Context, cfg config.Config, in RepairInput, deps RepairDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if in.Auth.Bin == "" {
		in.Auth = mergeAuth(authFromConfig(cfg), in.Auth)
	} else {
		in.Auth = mergeAuth(Auth{User: "SYSDBA"}, in.Auth)
	}
	in.Database = winops.CleanPath(in.Database)
	if in.Database == "" {
		in.Database = DefaultDatabasePath(cfg)
	}
	if !winops.IsAbsPath(in.Database) && !winops.FileExists(in.Database) {
		in.Database = filepath.Join(cfg.Firebird.DataDir, in.Database)
	}
	if err := requireTool(in.Auth.Bin, "gfix"); err != nil {
		return err
	}
	if err := requireTool(in.Auth.Bin, "gbak"); err != nil {
		return err
	}
	if !winops.FileExists(in.Database) {
		return fmt.Errorf("banco Firebird não encontrado: %s", in.Database)
	}

	cmd := deps.cmd()
	expected := winops.BaseName(in.Database)

	r.BeginStep(0)
	r.Log("[1/3] Validando banco com gfix -v -full...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gfix", RepairValidateArgs(in.Auth, in.Database)); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return fmt.Errorf("gfix -full: %w", err)
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("AVISO: gfix -mend altera o banco e pode causar perda de dados.")
	r.Log("Confirme digitando o nome do banco: " + expected)
	if !confirmMatches(in.ConfirmName, expected) {
		msg := fmt.Sprintf("confirmação recusada: digite exatamente o nome do banco %q antes do gfix -mend", expected)
		r.CompleteStep(1, job.StatusError, msg)
		return fmt.Errorf("%s", msg)
	}
	r.Log("[2/3] Reparando banco com gfix -mend...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gfix", RepairMendArgs(in.Auth, in.Database)); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("gfix -mend: %w", err)
	}
	r.CompleteStep(1, job.StatusOK, "")

	out := filepath.Join(filepath.Dir(in.Database), adjustedBackupName)
	r.BeginStep(2)
	r.Log("[3/3] Gerando backup " + out + "...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gbak", RepairBackupArgs(in.Auth, in.Database, out)); err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return fmt.Errorf("gbak backup: %w", err)
	}
	r.Log("Backup gerado em: " + out)
	r.CompleteStep(2, job.StatusOK, out)
	return nil
}
