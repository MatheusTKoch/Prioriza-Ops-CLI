package tui

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"prioriza-ops-cli/internal/config"
)

func TestValidateTabPasswordCorrectAndWrong(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-correta"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	if !ValidateTabPassword("senha-correta", string(hash)) {
		t.Fatal("correct password should succeed")
	}
	if ValidateTabPassword("senha-errada", string(hash)) {
		t.Fatal("wrong password should fail")
	}
	if ValidateTabPassword("", string(hash)) {
		t.Fatal("empty password should fail")
	}
	if ValidateTabPassword("senha-correta", "") {
		t.Fatal("empty hash should fail")
	}
}

func TestValidateTabPasswordAgainstConfigHashRejectsWrongPassword(t *testing.T) {
	cfg := config.Default()
	if ValidateTabPassword("senha-errada", cfg.TabPasswordHash) {
		t.Fatal("wrong password must not match config hash")
	}
}

func TestPasswordAttemptWrongPasswordDoesNotUnlock(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-correta"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	cfg := config.Default()
	cfg.TabPasswordHash = string(hash)

	m := NewModel(&cfg)
	m.pendingTab = TabUtilitarios
	m.screen = screenPassword
	m.applyPasswordAttempt("senha-errada")

	if m.unlocked {
		t.Fatal("wrong password must not unlock Utilitários Prioriza")
	}
	if m.screen != screenPassword {
		t.Fatalf("wrong password should keep the password modal, screen=%v", m.screen)
	}
	if m.tabIndex == TabUtilitarios && m.unlocked {
		t.Fatal("wrong password must not enter the protected tab")
	}
}

func TestPasswordAttemptCorrectPasswordUnlocks(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-correta"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	cfg := config.Default()
	cfg.TabPasswordHash = string(hash)

	m := NewModel(&cfg)
	m.pendingTab = TabUtilitarios
	m.screen = screenPassword
	m.applyPasswordAttempt("senha-correta")

	if !m.unlocked {
		t.Fatal("correct password should unlock Utilitários Prioriza")
	}
	if m.tabIndex != TabUtilitarios {
		t.Fatalf("tab index = %d, want Utilitários", m.tabIndex)
	}
	if m.screen != screenMenu {
		t.Fatalf("screen = %v, want menu", m.screen)
	}
}
