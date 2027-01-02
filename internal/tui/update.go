package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type updateTickMsg time.Time

type updateDoneMsg struct{}

type updateSplashState struct {
	mu     sync.Mutex
	status string
}

func (s *updateSplashState) set(status string) {
	if s == nil || strings.TrimSpace(status) == "" {
		return
	}
	s.mu.Lock()
	s.status = status
	s.mu.Unlock()
}

func (s *updateSplashState) get() string {
	if s == nil {
		return "Verificando atualizações..."
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status == "" {
		return "Verificando atualizações..."
	}
	return s.status
}

type updateSplashSession struct {
	state     *updateSplashState
	cancel    context.CancelFunc
	cancelled atomic.Bool
	panicVal  any
}

func (s *updateSplashSession) requestCancel() {
	if s == nil {
		return
	}
	s.cancelled.Store(true)
	if s.cancel != nil {
		s.cancel()
	}
}

type updateSplashModel struct {
	session *updateSplashSession
	done    <-chan struct{}
	width   int
	height  int
}

// UpdateSplashOutcome is the result of the startup verification screen.
type UpdateSplashOutcome struct {
	Cancelled bool
	Err       error
}

var runUpdateSplashProgram = defaultRunUpdateSplashProgram

func defaultRunUpdateSplashProgram(model tea.Model) (tea.Model, error) {
	p := tea.NewProgram(model, tea.WithAltScreen())
	return p.Run()
}

// RunUpdateSplash shows a short Portuguese verification screen while work runs.
// If the TUI cannot start, work still runs so a failed splash never blocks the menu.
// Ctrl+C cancels the work context so a download can stop before the binary swap.
func RunUpdateSplash(work func(ctx context.Context, report func(string))) UpdateSplashOutcome {
	if work == nil {
		return UpdateSplashOutcome{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	session := &updateSplashSession{
		state:  &updateSplashState{status: "Verificando atualizações..."},
		cancel: cancel,
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if rec := recover(); rec != nil {
				session.panicVal = rec
			}
		}()
		work(ctx, session.state.set)
	}()

	model := updateSplashModel{
		session: session,
		done:    done,
		width:   80,
		height:  24,
	}
	_, _ = runUpdateSplashProgram(model)
	<-done

	out := UpdateSplashOutcome{Cancelled: session.cancelled.Load()}
	if session.panicVal != nil {
		out.Err = fmt.Errorf("pânico na atualização automática: %v", session.panicVal)
	}
	return out
}

func (m updateSplashModel) Init() tea.Cmd {
	return tea.Batch(m.waitDone(), updateTick())
}

func (m updateSplashModel) waitDone() tea.Cmd {
	return func() tea.Msg {
		if m.done != nil {
			<-m.done
		}
		return updateDoneMsg{}
	}
}

func updateTick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg {
		return updateTickMsg(t)
	})
}

func (m updateSplashModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case updateTickMsg:
		return m, updateTick()
	case updateDoneMsg:
		return m, tea.Quit
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			if m.session != nil {
				m.session.requestCancel()
			}
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m updateSplashModel) View() string {
	title := titleStyle.Render("Prioriza Ops CLI")
	status := "Verificando atualizações..."
	if m.session != nil {
		status = m.session.state.get()
	}
	body := boxStyle.Width(max(m.width-4, 36)).Render(
		titleStyle.Render("Atualização") + "\n\n" + status,
	)
	footer := footerStyle.Render("Aguarde. Ctrl+C cancela. Se a verificação falhar, o menu abre na versão atual.")
	return lipgloss.JoinVertical(lipgloss.Left, title, "", body, "", footer)
}

// WriteStartupUpdateLog records a startup auto-update failure using the same
// timestamped log files as the other CLI jobs.
func WriteStartupUpdateLog(logsDir string, now time.Time, message string) (string, error) {
	message = strings.TrimSpace(message)
	if message == "" {
		return "", nil
	}
	file, path, err := openExecLog(logsDir, "startup-update", now)
	if err != nil {
		return "", err
	}
	if file == nil {
		return "", nil
	}
	defer file.Close()
	if _, err := fmt.Fprintf(file, "%s\n", message); err != nil {
		return path, fmt.Errorf("gravar log da atualização: %w", err)
	}
	return path, nil
}

// FormatStartupUpdateWarning is the brief menu notice shown after a failed startup update.
func FormatStartupUpdateWarning(logPath string) string {
	warning := "Aviso: a atualização automática falhou. O menu abriu na versão atual."
	if name := strings.TrimSpace(logPath); name != "" {
		warning += " Detalhes em " + name + "."
	}
	return warning
}

// RecordStartupUpdateFailure writes the failure to the logs folder when possible
// and returns the Portuguese warning shown in the menu.
func RecordStartupUpdateFailure(logsDir string, now time.Time, err error) string {
	if err == nil {
		return ""
	}
	path, logErr := WriteStartupUpdateLog(logsDir, now, "erro: "+err.Error())
	if logErr != nil {
		fmt.Fprintf(os.Stderr, "erro: não foi possível gravar o log da atualização: %v\n", logErr)
	}
	name := ""
	if strings.TrimSpace(path) != "" {
		name = filepath.Base(path)
	}
	return FormatStartupUpdateWarning(name)
}
