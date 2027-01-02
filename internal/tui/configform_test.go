package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"prioriza-ops-cli/internal/config"
)

func withTempUserData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	config.SetUserDataDirOverride(dir)
	t.Cleanup(func() { config.SetUserDataDirOverride(testUserDataDir) })
	return dir
}

func systemUpdateIndex() int {
	for i, item := range Tabs()[TabSistema].Items {
		if item.ID == ItemSystemUpdate {
			return i
		}
	}
	return -1
}

func TestNewModelLogsPathUsesUserDataDir(t *testing.T) {
	userDir := withTempUserData(t)
	cfg := config.Default()
	m := NewModel(&cfg)
	want := filepath.Join(userDir, config.DefaultLogsDir)
	if m.dataDir != userDir {
		t.Fatalf("dataDir = %q, want %q", m.dataDir, userDir)
	}
	if m.logsPath != want {
		t.Fatalf("logsPath = %q, want %q", m.logsPath, want)
	}
	if strings.Contains(m.logsPath, string(filepath.Separator)+"logs") && filepath.Base(m.logsPath) == "logs" {
		t.Fatalf("logs path still points beside the executable: %q", m.logsPath)
	}
}

func TestEditConfigOpensFormWithoutTabPassword(t *testing.T) {
	userDir := withTempUserData(t)
	cfg := config.Default()
	if _, err := config.LoadOrCreate(userDir); err != nil {
		t.Fatal(err)
	}
	m := NewModel(&cfg)
	m.tabIndex = TabSistema
	m.itemIndex = 0

	_, cmd := m.activate()
	if m.screen != screenConfig {
		t.Fatalf("screen = %v, want config form", m.screen)
	}
	if m.form == nil {
		t.Fatal("Editar configuração must open a form")
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			updated, _ := m.Update(msg)
			m = updated.(*Model)
		}
	}

	view := m.configFormView()
	if strings.Contains(view, cfg.TabPasswordHash) {
		t.Fatal("config form must not expose the Utilitários tab password hash")
	}
	if strings.Contains(strings.ToLower(view), "tab_password") {
		t.Fatal("config form must not mention the tab password hash field")
	}
	for _, want := range []string{"Editar configuração", "PostgreSQL", "Senha"} {
		if !strings.Contains(view, want) {
			t.Fatalf("config form missing %q:\n%s", want, view)
		}
	}
}

func TestSaveEditedConfigUpdatesModelAndKeepsTabHash(t *testing.T) {
	userDir := withTempUserData(t)
	cfg := config.Default()
	cfg.TabPasswordHash = "$2a$10$customhashvalueforunittestonlyxxxx"
	if err := config.Save(userDir, cfg); err != nil {
		t.Fatal(err)
	}

	m := NewModel(&cfg)
	m.dataDir = userDir
	m.configDraft = configFormValuesFrom(cfg)
	m.configDraft.PGHost = "10.0.0.20"
	m.configDraft.PGPassword = "nova-senha-pg"
	m.configDraft.FBPassword = "nova-senha-fb"
	m.configDraft.Integrators = "svc_a, svc_b"
	m.configDraft.LogsDir = "custom-logs"
	m.configDraft.ConfirmSave = true

	if err := m.saveEditedConfig(); err != nil {
		t.Fatalf("saveEditedConfig: %v", err)
	}
	if m.cfg.Postgres.Host != "10.0.0.20" {
		t.Fatalf("running model host = %q", m.cfg.Postgres.Host)
	}
	if m.cfg.Postgres.Password != "nova-senha-pg" || m.cfg.Firebird.Password != "nova-senha-fb" {
		t.Fatal("running model must use the saved database passwords")
	}
	if len(m.cfg.Integrators) != 2 || m.cfg.Integrators[0] != "svc_a" || m.cfg.Integrators[1] != "svc_b" {
		t.Fatalf("integrators = %#v", m.cfg.Integrators)
	}
	if m.cfg.TabPasswordHash != cfg.TabPasswordHash {
		t.Fatal("saving config must keep the existing tab password hash")
	}
	wantLogs := filepath.Join(userDir, "custom-logs")
	if m.logsPath != wantLogs {
		t.Fatalf("logsPath after save = %q, want %q", m.logsPath, wantLogs)
	}
	if _, err := os.Stat(wantLogs); err != nil {
		t.Fatalf("saved relative logs dir missing: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(userDir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var written config.Config
	if err := yaml.Unmarshal(data, &written); err != nil {
		t.Fatal(err)
	}
	if written.Postgres.Host != "10.0.0.20" || written.LogsDir != "custom-logs" {
		t.Fatalf("saved yaml = %+v", written)
	}
	if written.TabPasswordHash != cfg.TabPasswordHash {
		t.Fatal("saved yaml must keep the tab password hash")
	}
	if strings.Contains(string(data), "tab_password:") {
		t.Fatal("saved yaml must not store a plaintext tab password")
	}
}

func TestSaveEditedConfigAbsoluteLogsDir(t *testing.T) {
	userDir := withTempUserData(t)
	absLogs := filepath.Join(t.TempDir(), "abs-logs")
	cfg := config.Default()
	m := NewModel(&cfg)
	m.dataDir = userDir
	m.configDraft = configFormValuesFrom(cfg)
	m.configDraft.LogsDir = absLogs
	m.configDraft.ConfirmSave = true

	if err := m.saveEditedConfig(); err != nil {
		t.Fatalf("saveEditedConfig: %v", err)
	}
	if m.logsPath != absLogs {
		t.Fatalf("absolute logsPath = %q, want %q", m.logsPath, absLogs)
	}
	if strings.HasPrefix(m.logsPath, userDir) {
		t.Fatalf("absolute logs dir must not be joined to the data dir: %q", m.logsPath)
	}
}

func TestSaveEditedConfigRejectsEscapingLogsDir(t *testing.T) {
	userDir := withTempUserData(t)
	cfg := config.Default()
	if err := config.Save(userDir, cfg); err != nil {
		t.Fatal(err)
	}

	escapes := []string{"..", "../escaped-logs", `..\escaped-logs`}
	for _, logsDir := range escapes {
		m := NewModel(&cfg)
		m.dataDir = userDir
		m.configDraft = configFormValuesFrom(cfg)
		m.configDraft.LogsDir = logsDir
		m.configDraft.ConfirmSave = true

		err := m.saveEditedConfig()
		if err == nil {
			t.Fatalf("saveEditedConfig(%q) should reject escape", logsDir)
		}
		if !strings.Contains(err.Error(), "PriorizaOps") {
			t.Fatalf("saveEditedConfig(%q) error = %q", logsDir, err)
		}
		if err := m.validateLogsDirInput(logsDir); err == nil {
			t.Fatalf("form validation should reject %q", logsDir)
		}

		sibling := filepath.Join(filepath.Dir(userDir), "escaped-logs")
		if _, statErr := os.Stat(sibling); statErr == nil {
			t.Fatalf("escaping logs dir was created: %q", sibling)
		}

		loaded, loadErr := config.Load(userDir)
		if loadErr != nil {
			t.Fatal(loadErr)
		}
		if loaded.LogsDir != cfg.LogsDir {
			t.Fatalf("rejected save must keep previous logs_dir, got %q", loaded.LogsDir)
		}
	}
}
