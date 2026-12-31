package tui

import (
	"errors"

	"prioriza-ops-cli/internal/runner"
)

// ErrAdminRequired is returned when an action needs elevation and the process is not admin.
var ErrAdminRequired = errors.New("esta ação requer privilégios de Administrador. Feche o programa e reabra o Prioriza Ops CLI como Administrador")

// CheckAdminGate blocks actions that require Administrator when the process is not elevated.
func CheckAdminGate(requiresAdmin bool) error {
	if requiresAdmin && !runner.IsAdmin() {
		return ErrAdminRequired
	}
	return nil
}
