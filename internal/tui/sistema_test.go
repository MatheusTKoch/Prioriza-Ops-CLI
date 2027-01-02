package tui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/updater"
)

func TestFormatLocalVersion(t *testing.T) {
	if got := FormatLocalVersion("0.1.0"); got != "Versão local: 0.1.0" {
		t.Fatalf("local version = %q", got)
	}
	if got := FormatLocalVersion("dev"); !strings.Contains(got, "dev") || !strings.Contains(got, "desenvolvimento") {
		t.Fatalf("dev version = %q", got)
	}
	if got := FormatLocalVersion(""); !strings.Contains(got, "dev") {
		t.Fatalf("empty version = %q", got)
	}
}

func TestFormatRemoteVersionMessages(t *testing.T) {
	newer := &updater.Result{
		LocalVersion: "0.1.0",
		Release:      updater.Release{Version: "0.2.0", Notes: "corrige backup"},
		Newer:        true,
	}
	got := FormatRemoteVersion("0.1.0", newer, nil)
	if !strings.Contains(got, "0.2.0") || !strings.Contains(got, "atualização disponível") {
		t.Fatalf("newer remote = %q", got)
	}

	same := &updater.Result{Release: updater.Release{Version: "0.1.0"}}
	got = FormatRemoteVersion("0.1.0", same, nil)
	if !strings.Contains(got, "já está atualizado") {
		t.Fatalf("same remote = %q", got)
	}

	got = FormatRemoteVersion("dev", newer, nil)
	if !strings.Contains(got, "0.2.0") || !strings.Contains(got, "dev") {
		t.Fatalf("dev remote = %q", got)
	}

	got = FormatRemoteVersion("0.1.0", nil, updater.ErrNoRelease)
	if !strings.Contains(got, "nenhuma release") {
		t.Fatalf("no release = %q", got)
	}

	got = FormatRemoteVersion("0.1.0", nil, context.DeadlineExceeded)
	if !strings.Contains(got, "não foi possível consultar") {
		t.Fatalf("check failure = %q", got)
	}

	notes := FormatReleaseNotes(newer, nil)
	if !strings.Contains(notes, "corrige backup") {
		t.Fatalf("notes = %q", notes)
	}
	if FormatReleaseNotes(nil, updater.ErrNoRelease) != "" {
		t.Fatal("failed check must not invent release notes")
	}
}

func TestListRecentLogsTempDir(t *testing.T) {
	dir := t.TempDir()
	older := filepath.Join(dir, "older.log")
	newer := filepath.Join(dir, "newer.log")
	if err := os.WriteFile(older, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newer, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatal(err)
	}

	got, err := ListRecentLogs(dir, 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d files, want 2", len(got))
	}
	if got[0].Name != "newer.log" || got[1].Name != "older.log" {
		t.Fatalf("order = %#v, want newer then older", got)
	}

	empty := FormatRecentLogs(t.TempDir(), 8)
	if !strings.Contains(empty, "vazia") {
		t.Fatalf("empty logs = %q", empty)
	}

	listed := FormatRecentLogs(dir, 1)
	if !strings.Contains(listed, "newer.log") {
		t.Fatalf("recent list = %q", listed)
	}
	if strings.Contains(listed, "older.log") {
		t.Fatalf("limit should keep only the newest file: %q", listed)
	}
}

func TestSistemaViewShowsVersionsAndLogs(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabSistema
	m.version = "0.1.0"
	m.logsPath = t.TempDir()
	m.sistemaCheck = &updater.Result{
		Release: updater.Release{Version: "0.2.0", Notes: "notas da 0.2.0"},
		Newer:   true,
	}

	view := m.sistemaView()
	for _, want := range []string{
		"Sistema / Configuração",
		"Versão local: 0.1.0",
		"Versão remota: 0.2.0",
		"notas da 0.2.0",
		"Editar configuração",
		"Verificar e Atualizar Agora",
		"pasta de logs está vazia",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestDevUpdateActionIsRefused(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabSistema
	m.itemIndex = systemUpdateIndex()
	m.version = "dev"

	m.activate()
	if m.screen != screenBlocked {
		t.Fatalf("screen = %v, want blocked", m.screen)
	}
	if m.exec != nil {
		t.Fatal("dev builds must not start the update job")
	}
	if !strings.Contains(m.blockMsg, "dev") {
		t.Fatalf("block message = %q", m.blockMsg)
	}
}

func TestUpdateActionWiringWithoutGitHub(t *testing.T) {
	payload := []byte("new-linux-binary")
	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/MatheusTKoch/Prioriza-Ops-CLI/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.2.0",
			"name":     "Prioriza Ops CLI v0.2.0",
			"body":     "notas de teste",
			"assets": []map[string]string{
				{
					"name":                 "prioriza-ops-linux-amd64",
					"browser_download_url": srv.URL + "/download",
					"digest":               "sha256:" + digest,
				},
			},
		})
	})
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(payload)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := config.Default()
	m := NewModel(&cfg)
	m.version = "0.1.0"
	m.tabIndex = TabSistema
	m.deps.UpdateChecker = updater.New(updater.Options{
		HTTPClient: srv.Client(),
		BaseURL:    srv.URL,
		GOOS:       "linux",
		GOARCH:     "amd64",
		Timeout:    time.Second,
	})
	m.deps.UpdateHTTP = srv.Client()
	m.deps.UpdateFS = updater.OSFS{}
	m.deps.UpdateGOOS = "linux"
	m.deps.UpdateGOARCH = "amd64"
	m.deps.UpdateExePath = exePath
	m.deps.UpdateBaseURL = srv.URL

	item := Tabs()[TabSistema].Items[systemUpdateIndex()]
	if !isSistemaItem(item) {
		t.Fatal("update action must be wired as a sistema item")
	}
	job := buildSistemaJob(item, m)
	progress := NewProgress(job.Title, job.Steps)
	if err := RunJob(context.Background(), job, progress); err != nil {
		t.Fatalf("update job: %v", err)
	}
	if !m.updateApplied.Load() {
		t.Fatal("successful update must request reopen")
	}
	got, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("exe = %q, want updated payload", got)
	}
	old, err := os.ReadFile(exePath + ".old")
	if err != nil {
		t.Fatal(err)
	}
	if string(old) != "old-binary" {
		t.Fatalf(".old = %q", old)
	}
}

func TestSelectSistemaTabChecksRemoteVersion(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/MatheusTKoch/Prioriza-Ops-CLI/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.3.0",
			"body":     "notas 0.3.0",
			"assets": []map[string]string{
				{
					"name":                 "prioriza-ops-linux-amd64",
					"browser_download_url": "https://example.test/prioriza-ops-linux-amd64",
					"digest":               "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
				},
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	cfg := config.Default()
	m := NewModel(&cfg)
	m.version = "0.1.0"
	m.deps.UpdateChecker = updater.New(updater.Options{
		HTTPClient: srv.Client(),
		BaseURL:    srv.URL,
		GOOS:       "linux",
		GOARCH:     "amd64",
		Timeout:    time.Second,
	})

	cmd := m.selectTab(TabSistema)
	if cmd == nil {
		t.Fatal("opening Sistema / Configuração must start a remote version check")
	}
	msg := cmd()
	check, ok := msg.(versionCheckMsg)
	if !ok {
		t.Fatalf("cmd msg = %T, want versionCheckMsg", msg)
	}
	m.applyVersionCheck(check)
	if m.sistemaCheck == nil || m.sistemaCheck.Release.Version != "0.3.0" {
		t.Fatalf("check = %+v err=%v", m.sistemaCheck, m.sistemaCheckErr)
	}
}

func TestProductionReopenUsesPathCapturedBeforeSwap(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("new-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(exePath, exePath+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exePath, []byte("swapped-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	m := NewModel(&cfg)
	m.deps.UpdateExePath = ""
	m.exePath = exePath
	m.updateApplied.Store(true)

	var restarted string
	m.deps.UpdateRestart = func(exe string, args []string) error {
		restarted = exe
		return nil
	}

	if got := m.reopenExecutablePath(); got != exePath {
		t.Fatalf("reopen path = %q, want captured %q", got, exePath)
	}
	live, err := updater.CurrentExecutable()
	if err != nil {
		t.Fatal(err)
	}
	if m.reopenExecutablePath() == live {
		t.Fatal("production reopen must not look up the executable again after the swap")
	}

	_, cmd := m.reopenAfterUpdate()
	if restarted != "" {
		t.Fatal("reopen must not start the new process before the TUI releases the terminal")
	}
	if cmd == nil {
		t.Fatal("successful reopen must quit the current TUI")
	}
	if err := m.finishPendingRestart(); err != nil {
		t.Fatal(err)
	}
	if restarted != exePath {
		t.Fatalf("restarted %q, want captured path %q", restarted, exePath)
	}
	if strings.HasSuffix(restarted, ".old") {
		t.Fatalf("restarted the leftover .old binary: %q", restarted)
	}
}

func TestFinishedUpdateEnterRestartsInsteadOfMenu(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("new-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	m := NewModel(&cfg)
	m.deps.UpdateExePath = ""
	m.exePath = exePath
	m.updateApplied.Store(true)
	m.screen = screenExec
	m.exec = NewExecution(Job{Title: "Verificar e Atualizar Agora", Steps: []string{"Reabrir o aplicativo"}})
	m.exec.progress.Finish()

	restarted := ""
	m.deps.UpdateRestart = func(exe string, args []string) error {
		restarted = exe
		return nil
	}

	_, cmd := m.updateExec(tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen == screenMenu {
		t.Fatal("Enter after a finished update must not return to the menu before restart")
	}
	if restarted != "" {
		t.Fatal("Enter must quit the TUI before starting the updated binary")
	}
	if cmd == nil {
		t.Fatal("Enter after a finished update must quit so the new binary can run")
	}
	if err := m.finishPendingRestart(); err != nil {
		t.Fatal(err)
	}
	if restarted != exePath {
		t.Fatalf("Enter restart path = %q, want %q", restarted, exePath)
	}

	m.pendingRestart = false
	m.screen = screenExec
	m.exec = NewExecution(Job{Title: "Verificar e Atualizar Agora", Steps: []string{"Reabrir o aplicativo"}})
	m.exec.progress.Finish()
	restarted = ""
	_, cmd = m.updateExec(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen == screenMenu {
		t.Fatal("Esc after a finished update must not return to the menu before restart")
	}
	if restarted != "" {
		t.Fatal("Esc must quit the TUI before starting the updated binary")
	}
	if cmd == nil {
		t.Fatal("Esc after a finished update must quit so the new binary can run")
	}
	if err := m.finishPendingRestart(); err != nil {
		t.Fatal(err)
	}
	if restarted != exePath {
		t.Fatalf("Esc restart path = %q, want %q", restarted, exePath)
	}
}
