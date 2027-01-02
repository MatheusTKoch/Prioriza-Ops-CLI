package tui

import (
	"os"
	"testing"

	"prioriza-ops-cli/internal/config"
)

// testUserDataDir keeps TUI tests away from the real ~/.config/PriorizaOps folder.
var testUserDataDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "prioriza-ops-tui-userdata-")
	if err != nil {
		panic(err)
	}
	testUserDataDir = dir
	config.SetUserDataDirOverride(dir)
	code := m.Run()
	config.SetUserDataDirOverride("")
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
