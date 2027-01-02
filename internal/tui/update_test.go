package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"prioriza-ops-cli/internal/config"
)

func TestUpdateSplashCtrlCCancelsWork(t *testing.T) {
	session := &updateSplashSession{
		state:  &updateSplashState{status: "Verificando atualizações..."},
		cancel: func() {},
	}
	cancelled := false
	session.cancel = func() { cancelled = true }
	model := updateSplashModel{session: session, width: 80, height: 24}

	_, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !session.cancelled.Load() || !cancelled {
		t.Fatal("Ctrl+C must cancel the startup update context")
	}
	if cmd == nil {
		t.Fatal("Ctrl+C must quit the splash")
	}
}

func TestRunUpdateSplashCancelStopsWaitingWork(t *testing.T) {
	original := runUpdateSplashProgram
	t.Cleanup(func() { runUpdateSplashProgram = original })

	started := make(chan struct{})
	runUpdateSplashProgram = func(model tea.Model) (tea.Model, error) {
		m := model.(updateSplashModel)
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Error("work did not start")
		}
		updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
		return updated, nil
	}

	outcome := RunUpdateSplash(func(ctx context.Context, report func(string)) {
		close(started)
		<-ctx.Done()
	})
	if !outcome.Cancelled {
		t.Fatal("splash must report Ctrl+C cancellation")
	}
	if outcome.Err != nil {
		t.Fatalf("cancel outcome err = %v", outcome.Err)
	}
}

func TestRunUpdateSplashRecordsPanic(t *testing.T) {
	original := runUpdateSplashProgram
	t.Cleanup(func() { runUpdateSplashProgram = original })
	runUpdateSplashProgram = func(model tea.Model) (tea.Model, error) {
		return model, nil
	}

	outcome := RunUpdateSplash(func(context.Context, func(string)) {
		panic("falha simulada")
	})
	if outcome.Err == nil || !strings.Contains(outcome.Err.Error(), "falha simulada") {
		t.Fatalf("panic outcome = %+v", outcome)
	}
}

func TestRecordStartupUpdateFailureWritesLogAndWarning(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2027, 1, 2, 15, 4, 5, 0, time.UTC)
	warning := RecordStartupUpdateFailure(dir, now, errors.New("consulta da release falhou"))
	if !strings.Contains(warning, "atualização automática falhou") {
		t.Fatalf("warning = %q", warning)
	}
	if !strings.Contains(warning, "startup-update.log") {
		t.Fatalf("warning must mention the log file: %q", warning)
	}

	matches, err := filepath.Glob(filepath.Join(dir, "*-startup-update.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("log files = %v", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "consulta da release falhou") {
		t.Fatalf("log content = %q", data)
	}
}

func TestMenuShowsStartupWarning(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.startupWarning = FormatStartupUpdateWarning("20270102-150405-startup-update.log")
	view := m.menuView()
	if !strings.Contains(view, "atualização automática falhou") {
		t.Fatalf("menu missing warning:\n%s", view)
	}

	m.tabIndex = TabSistema
	sistema := m.sistemaView()
	if !strings.Contains(sistema, "atualização automática falhou") {
		t.Fatalf("sistema view missing warning:\n%s", sistema)
	}
}
