package windows

import (
	"context"
	"fmt"
	"runtime"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const (
	uacPolicyKey = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`

	uacConfirmMessage = "Esta ação vai definir o Controle de Conta de Usuário (UAC) para Nunca notificar. EnableLUA não será alterado. O Windows pode pedir para encerrar a sessão. Continuar?"

	windowsOnlyMessage = "Esta ação só funciona no Windows."
)

// DisableUACSteps are the steps of Desativar UAC.
var DisableUACSteps = []string{
	"Ler valores atuais do UAC",
	"Definir UAC para Nunca notificar",
}

// DisableUACDeps injects command execution, confirmation and the host OS.
type DisableUACDeps struct {
	Cmd     winops.Commander
	Confirm job.Confirmer
	GOOS    string
}

func (d DisableUACDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d DisableUACDeps) goos() string {
	if d.GOOS != "" {
		return d.GOOS
	}
	return runtime.GOOS
}

func (d DisableUACDeps) confirm() job.Confirmer {
	if d.Confirm != nil {
		return d.Confirm
	}
	return job.NopReporter{}
}

// DisableUAC sets the UAC slider to Never notify without changing EnableLUA.
func DisableUAC(ctx context.Context, deps DisableUACDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	if deps.goos() != "windows" {
		return skipWindowsOnly(r, DisableUACSteps)
	}

	r.Log(uacConfirmMessage)
	if err := deps.confirm().WaitConfirm(ctx, uacConfirmMessage); err != nil {
		r.Log("Operação cancelada pelo usuário. O UAC não foi alterado.")
		return err
	}

	cmd := deps.cmd()

	r.BeginStep(0)
	r.Log("[1/2] Lendo valores atuais do UAC...")
	logRegValue(ctx, cmd, r, "ConsentPromptBehaviorAdmin")
	logRegValue(ctx, cmd, r, "PromptOnSecureDesktop")
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/2] Definindo UAC para Nunca notificar...")
	if err := runRequired(ctx, cmd, r, "reg", "add", uacPolicyKey, "/v", "ConsentPromptBehaviorAdmin", "/t", "REG_DWORD", "/d", "0", "/f"); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("gravar ConsentPromptBehaviorAdmin: %w", err)
	}
	if err := runRequired(ctx, cmd, r, "reg", "add", uacPolicyKey, "/v", "PromptOnSecureDesktop", "/t", "REG_DWORD", "/d", "0", "/f"); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("gravar PromptOnSecureDesktop: %w", err)
	}
	r.Log("UAC definido para Nunca notificar. EnableLUA não foi alterado.")
	r.Log("O Windows pode pedir para encerrar a sessão para aplicar a alteração.")
	r.CompleteStep(1, job.StatusOK, "")
	return nil
}

func logRegValue(ctx context.Context, cmd winops.Commander, r job.Reporter, name string) {
	res, err := cmd.Run(ctx, "reg", []string{"query", uacPolicyKey, "/v", name}, winops.Options{})
	if out := winops.Combined(res); out != "" {
		r.Log(name + " atual:")
		r.Log(out)
	}
	if err != nil {
		r.Log("Não foi possível ler " + name + ": " + err.Error())
		return
	}
	if winops.Combined(res) == "" {
		r.Log(name + " atual: (sem saída)")
	}
}

func skipWindowsOnly(r job.Reporter, steps []string) error {
	r.Log(windowsOnlyMessage)
	for i := range steps {
		r.BeginStep(i)
		r.CompleteStep(i, job.StatusSkipped, windowsOnlyMessage)
	}
	return fmt.Errorf("%s", windowsOnlyMessage)
}

func runRequired(ctx context.Context, cmd winops.Commander, r job.Reporter, name string, args ...string) error {
	res, err := cmd.Run(ctx, name, args, winops.Options{})
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if err != nil {
		r.Log("Erro (" + winops.FormatCmd(name, args) + "): " + err.Error())
		return err
	}
	return nil
}
