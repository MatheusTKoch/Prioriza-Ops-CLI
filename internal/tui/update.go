package tui

import (
	"strings"
	"sync"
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

type updateSplashModel struct {
	state  *updateSplashState
	done   <-chan struct{}
	width  int
	height int
}

// RunUpdateSplash shows a short Portuguese verification screen while work runs.
// If the TUI cannot start, work still runs so a failed splash never blocks the menu.
func RunUpdateSplash(work func(report func(string))) error {
	if work == nil {
		return nil
	}

	state := &updateSplashState{status: "Verificando atualizações..."}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = recover() }()
		work(state.set)
	}()

	model := updateSplashModel{
		state:  state,
		done:   done,
		width:  80,
		height: 24,
	}
	p := tea.NewProgram(model, tea.WithAltScreen())
	_, _ = p.Run()
	<-done
	return nil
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
			return m, tea.Quit
		}
	}
	return m, nil
}

func (m updateSplashModel) View() string {
	title := titleStyle.Render("Prioriza Ops CLI")
	body := boxStyle.Width(max(m.width-4, 36)).Render(
		titleStyle.Render("Atualização") + "\n\n" + m.state.get(),
	)
	footer := footerStyle.Render("Aguarde. Se a verificação falhar, o menu abre na versão atual.")
	return lipgloss.JoinVertical(lipgloss.Left, title, "", body, "", footer)
}
