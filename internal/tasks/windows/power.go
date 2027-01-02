package windows

import (
	"context"
	"fmt"
	"runtime"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const (
	schemeCurrent = "SCHEME_CURRENT"

	subSleep      = "238c9fa8-0aad-41ed-83f4-97be242c8f20"
	standbyIdle   = "29f6c1db-86da-48c5-9fdb-f2b67b1f44da"
	hibernateIdle = "9d7815a6-7ee4-497e-8888-515a05f02364"

	subDisk  = "0012ee47-9041-4b5d-9b77-535fba8b1442"
	diskIdle = "6738e2c4-e8a5-4a42-b16a-e040e769756e"

	subUSB              = "2a737441-1930-4402-8d77-b2bebba308a3"
	usbSelectiveSuspend = "48e6b7a6-50f5-4782-a5d4-53bb8f07e226"

	subPCIExpress = "501a4d13-42af-4429-9fd1-a8218c268e20"
	aspmSetting   = "ee12f906-d277-404b-b6da-e5fa1a576df5"

	powerConfirmMessage = "Esta ação vai ajustar o plano de energia atual: suspender o computador, hibernar e desligar o disco rígido em Nunca; suspensão seletiva USB desativada; PCI Express Link State desativado. O tempo de desligamento do monitor não será alterado. Continuar?"
)

// AdjustPowerSteps are the steps of Ajustar Opções de Energia.
var AdjustPowerSteps = []string{
	"Suspender o computador: Nunca",
	"Hibernar: Nunca",
	"Desligar o disco rígido: Nunca",
	"Suspensão seletiva USB: Desativada",
	"PCI Express Link State: Desativado",
	"Reativar o plano de energia atual",
}

// AdjustPowerDeps injects command execution, confirmation and the host OS.
type AdjustPowerDeps struct {
	Cmd     winops.Commander
	Confirm job.Confirmer
	GOOS    string
}

func (d AdjustPowerDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d AdjustPowerDeps) goos() string {
	if d.GOOS != "" {
		return d.GOOS
	}
	return runtime.GOOS
}

func (d AdjustPowerDeps) confirm() job.Confirmer {
	if d.Confirm != nil {
		return d.Confirm
	}
	return job.NopReporter{}
}

type powerSetting struct {
	step     int
	label    string
	subgroup string
	setting  string
	value    string
}

var powerSettings = []powerSetting{
	{0, "Suspender o computador: Nunca", subSleep, standbyIdle, "0"},
	{1, "Hibernar: Nunca", subSleep, hibernateIdle, "0"},
	{2, "Desligar o disco rígido: Nunca", subDisk, diskIdle, "0"},
	{3, "Suspensão seletiva USB: Desativada", subUSB, usbSelectiveSuspend, "0"},
	{4, "PCI Express Link State: Desativado", subPCIExpress, aspmSetting, "0"},
}

// AdjustPower applies the aligned sleep, disk, USB and PCI Express settings
// to the current power plan for AC and DC. Monitor timeout is left unchanged.
func AdjustPower(ctx context.Context, deps AdjustPowerDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if deps.goos() != "windows" {
		return skipWindowsOnly(r, AdjustPowerSteps)
	}

	r.Log(powerConfirmMessage)
	if err := deps.confirm().WaitConfirm(ctx, powerConfirmMessage); err != nil {
		r.Log("Operação cancelada pelo usuário. As opções de energia não foram alteradas.")
		return err
	}

	cmd := deps.cmd()
	total := len(AdjustPowerSteps)

	for _, setting := range powerSettings {
		r.BeginStep(setting.step)
		r.Log(fmt.Sprintf("[%d/%d] %s (AC e DC)...", setting.step+1, total, setting.label))
		if err := setPowerIndex(ctx, cmd, r, "/SETACVALUEINDEX", setting); err != nil {
			r.CompleteStep(setting.step, job.StatusError, err.Error())
			return err
		}
		if err := setPowerIndex(ctx, cmd, r, "/SETDCVALUEINDEX", setting); err != nil {
			r.CompleteStep(setting.step, job.StatusError, err.Error())
			return err
		}
		r.CompleteStep(setting.step, job.StatusOK, "")
	}

	last := len(AdjustPowerSteps) - 1
	r.BeginStep(last)
	r.Log(fmt.Sprintf("[%d/%d] Reativando o plano de energia atual...", last+1, total))
	if err := runRequired(ctx, cmd, r, "powercfg", "/SETACTIVE", schemeCurrent); err != nil {
		r.CompleteStep(last, job.StatusError, err.Error())
		return fmt.Errorf("reativar plano de energia atual: %w", err)
	}
	r.Log("Plano de energia atual reativado. O tempo de desligamento do monitor não foi alterado.")
	r.CompleteStep(last, job.StatusOK, "")
	return nil
}

func setPowerIndex(ctx context.Context, cmd winops.Commander, r job.Reporter, flag string, setting powerSetting) error {
	if err := runRequired(ctx, cmd, r, "powercfg", flag, schemeCurrent, setting.subgroup, setting.setting, setting.value); err != nil {
		return fmt.Errorf("%s %s: %w", flag, setting.label, err)
	}
	return nil
}
