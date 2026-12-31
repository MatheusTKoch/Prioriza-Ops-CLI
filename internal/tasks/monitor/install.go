package monitor

import (
	"context"
	"fmt"
	"path/filepath"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const (
	legacyMonitorService = "gen_monitor_apps"
	installerBaseName    = "monitor_de_apps"
)

// InstallSteps are the steps of Instalar Monitor.
var InstallSteps = []string{
	"Remover serviço gen_monitor_apps",
	"Remover serviço prioriza_monitor_apps",
	"Instalar monitor_de_apps",
	"Iniciar serviço do monitor",
}

// InstallDeps injects the command runner.
type InstallDeps struct {
	Cmd winops.Commander
}

func (d InstallDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// ResolveFolder strips quotes and falls back to the configured default.
func ResolveFolder(input, defaultDir string) string {
	folder := winops.StripQuotes(input)
	if folder == "" {
		folder = winops.StripQuotes(defaultDir)
	}
	return folder
}

// ResolveInstaller prefers monitor_de_apps.exe when present.
func ResolveInstaller(folder string) (string, error) {
	exe := filepath.Join(folder, installerBaseName+".exe")
	if winops.FileExists(exe) {
		return exe, nil
	}
	bare := filepath.Join(folder, installerBaseName)
	if winops.FileExists(bare) {
		return bare, nil
	}
	return "", fmt.Errorf("instalador %s não encontrado em %s", installerBaseName, folder)
}

// Install removes old monitor services, runs the silent installer and starts the new service.
func Install(ctx context.Context, cfg config.Config, folder string, deps InstallDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	cmd := deps.cmd()
	folder = ResolveFolder(folder, cfg.PriorizaExeDir)
	if !winops.DirExists(folder) {
		return fmt.Errorf("a pasta %s não existe", folder)
	}

	serviceName := cfg.MonitorService
	if serviceName == "" {
		serviceName = "prioriza_monitor_apps"
	}

	if err := removeServiceIfPresent(ctx, cmd, r, 0, legacyMonitorService); err != nil {
		return err
	}
	if err := removeServiceIfPresent(ctx, cmd, r, 1, serviceName); err != nil {
		return err
	}

	r.BeginStep(2)
	r.Log("[3/4] Instalando monitor em " + folder + "...")
	installer, err := ResolveInstaller(folder)
	if err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return err
	}
	r.Log("Executando " + filepath.Base(installer) + " /VERYSILENT /INSTALL")
	res, err := cmd.Run(ctx, installer, []string{"/VERYSILENT", "/INSTALL"}, winops.Options{Dir: folder})
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return fmt.Errorf("instalar monitor: %w", err)
	}
	r.CompleteStep(2, job.StatusOK, "")

	r.BeginStep(3)
	r.Log("[4/4] Iniciando serviço " + serviceName + "...")
	res, err = winops.StartService(ctx, cmd, serviceName)
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if err != nil {
		r.CompleteStep(3, job.StatusError, err.Error())
		return fmt.Errorf("iniciar %s: %w", serviceName, err)
	}
	r.CompleteStep(3, job.StatusOK, "")
	return nil
}

func removeServiceIfPresent(ctx context.Context, cmd winops.Commander, r job.Reporter, step int, name string) error {
	r.BeginStep(step)
	r.Log(fmt.Sprintf("[%d/4] Verificando serviço %s...", step+1, name))
	_, exists, err := winops.QueryService(ctx, cmd, name)
	if err != nil {
		r.CompleteStep(step, job.StatusError, err.Error())
		return err
	}
	if !exists {
		r.Log("Serviço " + name + " não encontrado.")
		r.CompleteStep(step, job.StatusSkipped, "serviço ausente")
		return nil
	}
	r.Log("Removendo serviço " + name + "...")
	if res, stopErr := winops.SCStop(ctx, cmd, name); stopErr != nil {
		r.Log("Aviso ao parar " + name + ": " + stopErr.Error())
		if out := winops.Combined(res); out != "" {
			r.Log(out)
		}
	}
	res, delErr := winops.SCDelete(ctx, cmd, name)
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if delErr != nil {
		r.CompleteStep(step, job.StatusError, delErr.Error())
		return fmt.Errorf("excluir serviço %s: %w", name, delErr)
	}
	r.CompleteStep(step, job.StatusOK, "")
	return nil
}
