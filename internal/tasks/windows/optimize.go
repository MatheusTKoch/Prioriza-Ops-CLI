package windows

import (
	"context"
	"fmt"
	"os"
	"time"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

// OptimizeSteps are the seven steps of Otimizar e Atualizar Horário.
var OptimizeSteps = []string{
	"Desabilitando Windows Update",
	"Desabilitando Telemetria e Diagnósticos",
	"Desabilitando SysMain (Superfetch)",
	"Desabilitando Indexação do Windows Search",
	"Desabilitando Otimização de Entrega (DoSvc)",
	"Limpando Arquivos Temporários",
	"Configurando servidores e sincronizando horário",
}

const ntpPeerList = "pool.ntp.br,0x8 time.google.com,0x8 b.ntp.br,0x8"

// OptimizeDeps injects command execution and temp folders.
type OptimizeDeps struct {
	Cmd         winops.Commander
	UserTemp    string
	WindowsTemp string
	Now         func() time.Time
}

func (d OptimizeDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d OptimizeDeps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d OptimizeDeps) userTemp() string {
	if d.UserTemp != "" {
		return d.UserTemp
	}
	if v := os.Getenv("TEMP"); v != "" {
		return v
	}
	return os.TempDir()
}

func (d OptimizeDeps) windowsTemp() string {
	if d.WindowsTemp != "" {
		return d.WindowsTemp
	}
	return `C:\Windows\Temp`
}

// Optimize runs the seven Windows optimization steps.
func Optimize(ctx context.Context, deps OptimizeDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	cmd := deps.cmd()

	r.BeginStep(0)
	r.Log("[1/7] Desabilitando Windows Update...")
	ignore(ctx, cmd, r, "net", "stop", "wuauserv")
	ignore(ctx, cmd, r, "sc", "config", "wuauserv", "start=", "disabled")
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/7] Desabilitando Telemetria e Diagnósticos...")
	ignore(ctx, cmd, r, "net", "stop", "DiagTrack")
	ignore(ctx, cmd, r, "sc", "config", "DiagTrack", "start=", "disabled")
	ignore(ctx, cmd, r, "net", "stop", "dmwappushservice")
	ignore(ctx, cmd, r, "sc", "config", "dmwappushservice", "start=", "disabled")
	ignore(ctx, cmd, r, "reg", "add", `HKLM\SOFTWARE\Policies\Microsoft\Windows\DataCollection`, "/v", "AllowTelemetry", "/t", "REG_DWORD", "/d", "0", "/f")
	r.CompleteStep(1, job.StatusOK, "")

	r.BeginStep(2)
	r.Log("[3/7] Desabilitando SysMain (Superfetch)...")
	ignore(ctx, cmd, r, "net", "stop", "SysMain")
	ignore(ctx, cmd, r, "sc", "config", "SysMain", "start=", "disabled")
	r.CompleteStep(2, job.StatusOK, "")

	r.BeginStep(3)
	r.Log("[4/7] Desabilitando Indexação do Windows Search...")
	ignore(ctx, cmd, r, "net", "stop", "WSearch")
	ignore(ctx, cmd, r, "sc", "config", "WSearch", "start=", "disabled")
	r.CompleteStep(3, job.StatusOK, "")

	r.BeginStep(4)
	r.Log("[5/7] Desabilitando Otimização de Entrega (DoSvc)...")
	ignore(ctx, cmd, r, "net", "stop", "DoSvc")
	ignore(ctx, cmd, r, "sc", "config", "DoSvc", "start=", "disabled")
	r.CompleteStep(4, job.StatusOK, "")

	r.BeginStep(5)
	r.Log("[6/7] Limpando Arquivos Temporários...")
	userRemoved, userFailed := cleanTempFiles(deps.userTemp(), r)
	winRemoved, winFailed := cleanTempFiles(deps.windowsTemp(), r)
	r.Log(fmt.Sprintf("Temps do usuário: %d removidos, %d em uso/erro.", userRemoved, userFailed))
	r.Log(fmt.Sprintf("Temps do Windows: %d removidos, %d em uso/erro.", winRemoved, winFailed))
	r.CompleteStep(5, job.StatusOK, fmt.Sprintf("%d removidos", userRemoved+winRemoved))

	r.BeginStep(6)
	r.Log("[7/7] Configurando servidores e sincronizando horário...")
	ignore(ctx, cmd, r, "net", "stop", "w32time")
	ignore(ctx, cmd, r, "sc", "config", "w32time", "start=", "auto")
	ignore(ctx, cmd, r, "net", "start", "w32time")
	ignore(ctx, cmd, r, "w32tm", "/config", "/syncfromflags:manual", "/manualpeerlist:"+ntpPeerList, "/reliable:YES")
	ignore(ctx, cmd, r, "reg", "add", `HKLM\SYSTEM\CurrentControlSet\Services\W32Time\Parameters`, "/v", "Type", "/t", "REG_SZ", "/d", "NTP", "/f")
	ignore(ctx, cmd, r, "w32tm", "/resync", "/rediscover")
	now := deps.now()
	r.Log("DATA ATUAL: " + now.Format("02/01/2006"))
	r.Log("HORA ATUAL: " + now.Format("15:04:05"))
	r.CompleteStep(6, job.StatusOK, now.Format("02/01/2006 15:04:05"))
	return nil
}

func ignore(ctx context.Context, cmd winops.Commander, r job.Reporter, name string, args ...string) {
	res, err := cmd.Run(ctx, name, args, winops.Options{})
	if err != nil {
		r.Log("Aviso (" + winops.FormatCmd(name, args) + "): " + err.Error())
		if out := winops.Combined(res); out != "" {
			r.Log(out)
		}
	}
}

func cleanTempFiles(root string, r job.Reporter) (removed, failed int) {
	if root == "" || !winops.DirExists(root) {
		r.Log("Pasta temporária ausente: " + root)
		return 0, 0
	}
	return winops.CleanDirFiles(root, os.Remove, func(path string, err error) {
		r.Log("Aviso ao acessar " + path + ": " + err.Error())
	}, func(path string, _ error) {
		r.Log("Arquivo em uso ou inacessível: " + path)
	})
}
