package tui

import (
	"testing"

	"prioriza-ops-cli/internal/config"
)

func TestNewModelDefaultsVersionToDev(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	if m.Version() != "dev" {
		t.Fatalf("Version() = %q, want dev", m.Version())
	}
}

func TestModelStoresProvidedVersion(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.version = "0.1.0"
	if m.Version() != "0.1.0" {
		t.Fatalf("Version() = %q, want 0.1.0", m.Version())
	}
}
