package firebird

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

// ComandoAntesSQL is the pre-backup sanitize script from script_rede.bat.
const ComandoAntesSQL = `DELETE FROM INTEGRADOR_ENVIO WHERE PROCESSADO = 'V';
DELETE FROM INTEGRADOR_RETORNO WHERE INTEGRADOR_RETORNO_ID != (SELECT MAX(INTEGRADOR_RETORNO_ID) FROM INTEGRADOR_RETORNO WHERE PROCESSADO = 'V');
`

// ComandoDepoisSQL is the post-restore sanitize script from script_rede.bat,
// including the incomplete WHERE EMPRESA_ID predicate from the original.
const ComandoDepoisSQL = `UPDATE PRODUTO_IMAGEM SET PRODUTO_IMAGEM.IMAGEM = NULL;
DELETE FROM DISTRIBUICAO_FISCAL;
UPDATE NOTA_FISCAL ITEM SET ITEM.ARQUIVO_XML = NULL, ITEM.ARQUIVO_CANCELADA_XML = NULL, ITEM.ARQUIVO_CCE_XML = NULL WHERE EMPRESA_ID;
UPDATE PRODUTO_LOG ITEM SET ITEM.JSON = NULL;
UPDATE PDV_CUPOM ITEM SET ITEM.NF_CONSUMIDOR_ARQUIVO_XML = NULL, ITEM.NF_CONSUMIDOR_XML_CANCELADA = NULL;
UPDATE MANIFESTO_DFE ITEM SET ITEM.ARQUIVO_XML = NULL, ITEM.ARQUIVO_CANCELADA_XML = NULL, ITEM.ARQUIVO_ENCERRADA_XML = NULL;
`

// SanitizeSteps are the steps of Firebird Saneamento/Rede.
var SanitizeSteps = []string{
	"Gravar comandos SQL",
	"Executar comandos antes do backup",
	"Backup do banco original",
	"Restore para banco novo",
	"Executar comandos depois do restore",
	"Backup do banco novo",
}

// SanitizeInput is the runtime input for the destructive Firebird sanitize.
type SanitizeInput struct {
	Auth        Auth
	DataDir     string
	DBName      string
	ConfirmName string
}

// SanitizeDeps injects command execution.
type SanitizeDeps struct {
	Cmd winops.Commander
}

func (d SanitizeDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// DefaultSanitizeName returns the config database stem, e.g. loja_.
func DefaultSanitizeName(cfg config.Config) string {
	return databaseStem(cfg.Firebird.Database)
}

// SanitizeISQLArgs returns isql arguments for a SQL file.
func SanitizeISQLArgs(auth Auth, db, sqlFile string) []string {
	return []string{"-user", auth.User, "-password", auth.Password, db, "-q", "-i", sqlFile}
}

// SanitizeBackupArgs returns the first gbak backup flags from script_rede.bat.
func SanitizeBackupArgs(auth Auth, db, out string) []string {
	return []string{"-v", "-l", "-USER", auth.User, "-PASS", auth.Password, db, out}
}

// SanitizeRestoreArgs returns gbak -v -r o arguments.
func SanitizeRestoreArgs(auth Auth, backup, dest string) []string {
	return []string{"-v", "-r", "o", "-USER", auth.User, "-PASS", auth.Password, backup, dest}
}

// SanitizeFinalBackupArgs returns the final gbak backup flags from script_rede.bat.
func SanitizeFinalBackupArgs(auth Auth, db, out string) []string {
	return []string{"-v", "-USER", auth.User, "-PASS", auth.Password, db, out}
}

// Sanitize runs the script_rede.bat flow. ConfirmName must match DBName.
func Sanitize(ctx context.Context, cfg config.Config, in SanitizeInput, deps SanitizeDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if in.Auth.Bin == "" {
		in.Auth = mergeAuth(authFromConfig(cfg), in.Auth)
	} else {
		in.Auth = mergeAuth(Auth{User: "SYSDBA"}, in.Auth)
	}
	in.DataDir = winops.StripQuotes(in.DataDir)
	if in.DataDir == "" {
		in.DataDir = cfg.Firebird.DataDir
	}
	in.DBName = databaseStem(in.DBName)
	if in.DBName == "" {
		in.DBName = DefaultSanitizeName(cfg)
	}
	if err := validateStem(in.DBName); err != nil {
		return err
	}
	if !confirmMatches(in.ConfirmName, in.DBName) {
		return fmt.Errorf("confirmação recusada: digite exatamente o nome do banco %q", in.DBName)
	}
	if !winops.DirExists(in.DataDir) {
		return fmt.Errorf("pasta de dados do Firebird não encontrada: %s", in.DataDir)
	}
	for _, tool := range []string{"isql", "gbak"} {
		if err := requireTool(in.Auth.Bin, tool); err != nil {
			return err
		}
	}

	dbPath := filepath.Join(in.DataDir, in.DBName+".FDB")
	if !winops.FileExists(dbPath) {
		return fmt.Errorf("banco Firebird não encontrado: %s", dbPath)
	}

	antesPath := filepath.Join(in.DataDir, "comando_antes.sql")
	depoisPath := filepath.Join(in.DataDir, "comando_depois.sql")
	fbkPath := filepath.Join(in.DataDir, in.DBName+".FBK")
	novoFDB := filepath.Join(in.DataDir, in.DBName+"_NOVO.FDB")
	novoFBK := filepath.Join(in.DataDir, in.DBName+"_NOVO.FBK")
	cmd := deps.cmd()

	r.BeginStep(0)
	r.Log("[1/6] Gravando comando_antes.sql e comando_depois.sql...")
	r.Log("Aviso: comando_depois.sql contém WHERE EMPRESA_ID incompleto, igual ao script original.")
	_ = os.Remove(antesPath)
	_ = os.Remove(depoisPath)
	if err := os.WriteFile(antesPath, []byte(ComandoAntesSQL), 0o644); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return fmt.Errorf("gravar comando_antes.sql: %w", err)
	}
	if err := os.WriteFile(depoisPath, []byte(ComandoDepoisSQL), 0o644); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return fmt.Errorf("gravar comando_depois.sql: %w", err)
	}
	r.CompleteStep(0, job.StatusOK, in.DataDir)

	_ = os.Remove(fbkPath)

	r.BeginStep(1)
	r.Log("[2/6] Rodando comandos antes do backup...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "isql", SanitizeISQLArgs(in.Auth, dbPath, antesPath)); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("isql comando_antes: %w", err)
	}
	r.CompleteStep(1, job.StatusOK, "")

	r.BeginStep(2)
	r.Log("[3/6] Fazendo backup para " + fbkPath + "...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gbak", SanitizeBackupArgs(in.Auth, dbPath, fbkPath)); err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return fmt.Errorf("gbak backup: %w", err)
	}
	r.CompleteStep(2, job.StatusOK, fbkPath)

	r.BeginStep(3)
	r.Log("[4/6] Restaurando para " + novoFDB + "...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gbak", SanitizeRestoreArgs(in.Auth, fbkPath, novoFDB)); err != nil {
		r.CompleteStep(3, job.StatusError, err.Error())
		return fmt.Errorf("gbak restore: %w", err)
	}
	r.CompleteStep(3, job.StatusOK, novoFDB)

	r.BeginStep(4)
	r.Log("[5/6] Rodando comandos depois do restore em " + novoFDB + "...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "isql", SanitizeISQLArgs(in.Auth, novoFDB, depoisPath)); err != nil {
		r.CompleteStep(4, job.StatusError, err.Error())
		return fmt.Errorf("isql comando_depois: %w", err)
	}
	r.CompleteStep(4, job.StatusOK, "")

	r.Log("Deletando arquivo do backup novo se existir...")
	_ = os.Remove(novoFBK)

	r.BeginStep(5)
	r.Log("[6/6] Fazendo backup do banco novo para " + novoFBK + "...")
	if _, err := runFB(ctx, cmd, r, in.Auth, "gbak", SanitizeFinalBackupArgs(in.Auth, novoFDB, novoFBK)); err != nil {
		r.CompleteStep(5, job.StatusError, err.Error())
		return fmt.Errorf("gbak backup novo: %w", err)
	}
	r.Log("Saneamento concluído. Banco novo: " + novoFDB)
	r.CompleteStep(5, job.StatusOK, novoFBK)
	return nil
}
