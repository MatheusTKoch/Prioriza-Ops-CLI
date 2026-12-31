package pg

import (
	"context"
	"fmt"
	"strconv"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const FirewallRuleName = "Postgre_entrada"

// FirewallSteps are the steps of Liberar PG no Firewall.
var FirewallSteps = []string{
	"Remover regra Postgre_entrada",
	"Adicionar regra de entrada TCP",
}

// FirewallDeps injects the command runner.
type FirewallDeps struct {
	Cmd winops.Commander
}

func (d FirewallDeps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// FirewallCommands returns the exact netsh sequence used by the job.
func FirewallCommands(port int) (deleteArgs, addArgs []string) {
	portStr := strconv.Itoa(port)
	deleteArgs = []string{"advfirewall", "firewall", "delete", "rule", "name=" + FirewallRuleName}
	addArgs = []string{
		"advfirewall", "firewall", "add", "rule",
		"name=" + FirewallRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=" + portStr,
		"enable=yes",
	}
	return deleteArgs, addArgs
}

// ApplyFirewall recreates the PostgreSQL inbound firewall rule.
func ApplyFirewall(ctx context.Context, cfg config.Config, deps FirewallDeps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	cmd := deps.cmd()
	port := cfg.Postgres.Port
	if port == 0 {
		port = 5432
	}
	deleteArgs, addArgs := FirewallCommands(port)

	r.BeginStep(0)
	r.Log("[1/2] Removendo regra " + FirewallRuleName + " se existir...")
	res, err := cmd.Run(ctx, "netsh", deleteArgs, winops.Options{})
	if err != nil {
		r.Log("Regra ausente ou já removida: " + err.Error())
		if out := winops.Combined(res); out != "" {
			r.Log(out)
		}
	} else {
		r.Log("Regra anterior removida.")
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log(fmt.Sprintf("[2/2] Adicionando regra de entrada TCP %d...", port))
	res, err = cmd.Run(ctx, "netsh", addArgs, winops.Options{})
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("adicionar regra de firewall: %w", err)
	}
	r.Log("Regra " + FirewallRuleName + " adicionada.")
	r.CompleteStep(1, job.StatusOK, "")
	return nil
}
