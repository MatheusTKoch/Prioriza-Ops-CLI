package tui

import (
	"strings"
	"testing"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/runner"
)

type fakeAdmin struct {
	admin bool
}

func (f fakeAdmin) IsAdmin() bool { return f.admin }

func TestAdminGateBlocksWhenRequiredAndNotAdmin(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	err := CheckAdminGate(true)
	if err == nil {
		t.Fatal("expected admin gate to block")
	}
	if !strings.Contains(err.Error(), "Administrador") {
		t.Fatalf("error should mention Administrator: %v", err)
	}
	if !strings.Contains(err.Error(), "inicialização") {
		t.Fatalf("error should say the app already requests Administrator at startup: %v", err)
	}
}

func TestAdminGateAllowsWhenAdmin(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: true})

	if err := CheckAdminGate(true); err != nil {
		t.Fatalf("admin process should pass the gate: %v", err)
	}
}

func TestAdminGateAllowsActionThatDoesNotRequireAdmin(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	if err := CheckAdminGate(false); err != nil {
		t.Fatalf("non-admin action should pass: %v", err)
	}
}

func TestSelectingAdminItemIsBlockedWhenNotAdmin(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	cfg := config.Default()
	m := NewModel(&cfg)
	m.unlocked = true
	m.tabIndex = TabUtilitarios
	m.itemIndex = 1 // Liberar PG no Firewall (Admin)

	m.activate()
	if m.screen != screenBlocked {
		t.Fatalf("screen = %v, want blocked", m.screen)
	}
	if m.exec != nil {
		t.Fatal("blocked admin action must not start execution")
	}
	if !strings.Contains(m.blockMsg, "Administrador") {
		t.Fatalf("block message: %q", m.blockMsg)
	}
	if !strings.Contains(m.blockMsg, "inicialização") {
		t.Fatalf("block message should say the app already requests Administrator at startup: %q", m.blockMsg)
	}
}
