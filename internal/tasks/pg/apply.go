package pg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"prioriza-ops-cli/assets"
	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

// ApplySteps are the seven steps of Aplicar Config PG 17.
var ApplySteps = []string{
	"Detectar instalação do PostgreSQL 17",
	"Verificar monitor e integradores",
	"Aguardar encerramento dos serviços",
	"Parar serviço do PostgreSQL 17",
	"Backup datado de postgresql.conf e pg_hba.conf",
	"Gravar arquivos de configuração",
	"Iniciar PostgreSQL 17 e validar porta",
}

// ApplyDeps are the injectable collaborators for Aplicar Config PG 17.
type ApplyDeps struct {
	Cmd     winops.Commander
	Ports   winops.PortChecker
	Now     func() time.Time
	Confirm job.Confirmer
}

func (d ApplyDeps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d ApplyDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d ApplyDeps) ports() winops.PortChecker {
	if d.Ports != nil {
		return d.Ports
	}
	return winops.TCPPortChecker{}
}

func (d ApplyDeps) confirm() job.Confirmer {
	if d.Confirm != nil {
		return d.Confirm
	}
	return job.NopReporter{}
}

// ApplyConfig runs the Aplicar Config PG 17 flow.
func ApplyConfig(ctx context.Context, cfg config.Config, deps ApplyDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	cmd := deps.cmd()

	r.BeginStep(0)
	r.Log("[1/7] Detectando instalação do PostgreSQL 17...")
	if err := detectInstall(cfg); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return err
	}
	r.Log("Bin: " + cfg.Postgres.Bin)
	r.Log("Data: " + cfg.Postgres.Data)
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/7] Verificando monitor e integradores...")
	running, err := runningWatchServices(ctx, cmd, cfg)
	if err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return err
	}
	if len(running) == 0 {
		r.Log("Nenhum monitor ou integrador em execução.")
		r.CompleteStep(1, job.StatusOK, "nenhum em execução")
		r.BeginStep(2)
		r.Log("[3/7] Nenhum serviço precisa ser encerrado.")
		r.CompleteStep(2, job.StatusSkipped, "nenhum serviço em execução")
	} else {
		for _, name := range running {
			r.Log("Em execução: " + name)
		}
		r.CompleteStep(1, job.StatusOK, fmt.Sprintf("%d em execução", len(running)))

		r.BeginStep(2)
		r.Log("[3/7] Aguardando encerramento dos serviços...")
		if err := waitForServicesStopped(ctx, cmd, running, deps.confirm(), r); err != nil {
			r.CompleteStep(2, job.StatusError, err.Error())
			return err
		}
		r.CompleteStep(2, job.StatusOK, "")
	}

	r.BeginStep(3)
	r.Log("[4/7] Parando serviço " + cfg.Postgres.Service + "...")
	if res, err := winops.StopService(ctx, cmd, cfg.Postgres.Service); err != nil {
		detail := err.Error()
		if out := winops.Combined(res); out != "" {
			r.Log(out)
		}
		r.CompleteStep(3, job.StatusError, detail)
		return fmt.Errorf("parar %s: %w", cfg.Postgres.Service, err)
	}
	if err := winops.WaitUntilStopped(ctx, cmd, cfg.Postgres.Service, 15); err != nil {
		r.CompleteStep(3, job.StatusError, err.Error())
		return err
	}
	r.Log("Serviço " + cfg.Postgres.Service + " parado.")
	r.CompleteStep(3, job.StatusOK, "")

	r.BeginStep(4)
	r.Log("[5/7] Criando backup datado...")
	backupDir, err := backupConfigs(cfg, deps.now())
	if err != nil {
		r.CompleteStep(4, job.StatusError, err.Error())
		return err
	}
	r.Log("Backup em: " + backupDir)
	r.CompleteStep(4, job.StatusOK, backupDir)

	r.BeginStep(5)
	r.Log("[6/7] Gravando postgresql.conf e pg_hba.conf...")
	if err := writeEmbeddedConfigs(cfg.Postgres.Data); err != nil {
		r.CompleteStep(5, job.StatusError, err.Error())
		return err
	}
	r.CompleteStep(5, job.StatusOK, "")

	r.BeginStep(6)
	r.Log("[7/7] Iniciando " + cfg.Postgres.Service + " e validando porta...")
	if res, err := winops.StartService(ctx, cmd, cfg.Postgres.Service); err != nil {
		if out := winops.Combined(res); out != "" {
			r.Log(out)
		}
		r.CompleteStep(6, job.StatusError, err.Error())
		return fmt.Errorf("iniciar %s: %w", cfg.Postgres.Service, err)
	}
	if err := waitPort(ctx, deps.ports(), cfg.Postgres.Host, cfg.Postgres.Port); err != nil {
		r.CompleteStep(6, job.StatusError, err.Error())
		return err
	}
	r.Log(fmt.Sprintf("Porta %d está escutando.", cfg.Postgres.Port))
	r.CompleteStep(6, job.StatusOK, "")
	return nil
}

func detectInstall(cfg config.Config) error {
	if cfg.Postgres.Bin == "" || !winops.DirExists(cfg.Postgres.Bin) {
		return fmt.Errorf("instalação do PostgreSQL 17 não encontrada em %s", cfg.Postgres.Bin)
	}
	if cfg.Postgres.Data == "" || !winops.DirExists(cfg.Postgres.Data) {
		return fmt.Errorf("pasta data do PostgreSQL 17 não encontrada em %s", cfg.Postgres.Data)
	}
	pgConf := filepath.Join(cfg.Postgres.Data, assets.PostgreSQLConfName)
	hbaConf := filepath.Join(cfg.Postgres.Data, assets.PgHBAConfName)
	if !winops.FileExists(pgConf) {
		return fmt.Errorf("arquivo %s não encontrado em %s", assets.PostgreSQLConfName, cfg.Postgres.Data)
	}
	if !winops.FileExists(hbaConf) {
		return fmt.Errorf("arquivo %s não encontrado em %s", assets.PgHBAConfName, cfg.Postgres.Data)
	}
	return nil
}

func watchServiceNames(cfg config.Config) []string {
	names := make([]string, 0, 1+len(cfg.Integrators))
	if cfg.MonitorService != "" {
		names = append(names, cfg.MonitorService)
	}
	for _, name := range cfg.Integrators {
		if name == "" || name == cfg.MonitorService {
			continue
		}
		names = append(names, name)
	}
	return names
}

func runningWatchServices(ctx context.Context, cmd winops.Commander, cfg config.Config) ([]string, error) {
	var running []string
	for _, name := range watchServiceNames(cfg) {
		ok, err := winops.ServiceRunning(ctx, cmd, name)
		if err != nil {
			return nil, err
		}
		if ok {
			running = append(running, name)
		}
	}
	return running, nil
}

func waitForServicesStopped(ctx context.Context, cmd winops.Commander, names []string, confirm job.Confirmer, r job.Reporter) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		still := make([]string, 0, len(names))
		for _, name := range names {
			ok, err := winops.ServiceRunning(ctx, cmd, name)
			if err != nil {
				return err
			}
			if ok {
				still = append(still, name)
			}
		}
		if len(still) == 0 {
			r.Log("Serviços encerrados. Continuando.")
			return nil
		}
		msg := "Os seguintes serviços ainda estão em execução: " + joinNames(still) +
			". Pare-os manualmente e confirme para continuar. O CLI não encerra o monitor automaticamente."
		r.Log(msg)
		if err := confirm.WaitConfirm(ctx, msg); err != nil {
			return err
		}
	}
}

func joinNames(names []string) string {
	out := ""
	for i, name := range names {
		if i > 0 {
			out += ", "
		}
		out += name
	}
	return out
}

func backupConfigs(cfg config.Config, now time.Time) (string, error) {
	stamp := now.Format("20060102-150405")
	dir := filepath.Join(cfg.Postgres.Data, "backup-prioriza-ops-"+stamp)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("criar pasta de backup: %w", err)
	}
	for _, name := range []string{assets.PostgreSQLConfName, assets.PgHBAConfName} {
		src := filepath.Join(cfg.Postgres.Data, name)
		data, err := os.ReadFile(src)
		if err != nil {
			return "", fmt.Errorf("ler %s para backup: %w", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return "", fmt.Errorf("gravar backup de %s: %w", name, err)
		}
	}
	return dir, nil
}

func writeEmbeddedConfigs(dataDir string) error {
	pg, err := assets.PostgreSQLConf()
	if err != nil {
		return fmt.Errorf("ler postgresql.conf embutido: %w", err)
	}
	hba, err := assets.PgHBAConf()
	if err != nil {
		return fmt.Errorf("ler pg_hba.conf embutido: %w", err)
	}
	if err := replaceFile(filepath.Join(dataDir, assets.PostgreSQLConfName), pg); err != nil {
		return err
	}
	if err := replaceFile(filepath.Join(dataDir, assets.PgHBAConfName), hba); err != nil {
		return err
	}
	return nil
}

func replaceFile(dest string, data []byte) error {
	tmp := dest + ".prioriza-ops.tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("gravar temporário %s: %w", tmp, err)
	}
	if err := os.Remove(dest); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmp)
		return fmt.Errorf("substituir %s: %w", dest, err)
	}
	if err := os.Rename(tmp, dest); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("renomear temporário para %s: %w", dest, err)
	}
	return nil
}

func waitPort(ctx context.Context, ports winops.PortChecker, host string, port int) error {
	var last error
	for i := 0; i < 15; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		last = ports.Listening(host, port)
		if last == nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	if last == nil {
		last = fmt.Errorf("porta %d não está escutando", port)
	}
	return last
}
