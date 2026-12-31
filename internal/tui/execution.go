package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"
)

type execEvent struct {
	kind   string
	index  int
	status StepStatus
	detail string
	line   string
	err    error
	reply  chan error
}

type execClosedMsg struct{}

// Execution is the reusable realtime execution view: current step, progress bar,
// live log and a final OK / PULADO / ERRO summary.
type Execution struct {
	job      Job
	progress *Progress
	viewport viewport.Model
	events   chan execEvent
	cancel   context.CancelFunc
	width    int
	height   int
	started  bool
	follow   bool
	runErr   error

	confirmMsg   string
	confirmReply chan error
	confirmValue bool
	confirmForm  *huh.Form
}

// NewExecution prepares the execution view for job. Call Init to start it.
func NewExecution(job Job) *Execution {
	vp := viewport.New(72, 10)
	return &Execution{
		job:      job,
		progress: NewProgress(job.Title, job.Steps),
		viewport: vp,
		width:    80,
		height:   24,
		follow:   true,
	}
}

// Progress returns the live progress model.
func (e *Execution) Progress() *Progress {
	if e == nil {
		return nil
	}
	return e.progress
}

// Done reports whether the job finished.
func (e *Execution) Done() bool {
	return e != nil && e.progress != nil && e.progress.Done
}

func (e *Execution) setSize(width, height int) {
	if width < 40 {
		width = 40
	}
	if height < 12 {
		height = 12
	}
	e.width = width
	e.height = height
	logHeight := height - 14
	if logHeight < 4 {
		logHeight = 4
	}
	e.viewport.Width = width - 6
	e.viewport.Height = logHeight
	e.refreshLog()
}

func (e *Execution) Init() tea.Cmd {
	if e.started {
		return nil
	}
	e.started = true
	e.events = make(chan execEvent, 1024)
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel

	go func() {
		reporter := channelReporter{ch: e.events}
		var err error
		if e.job.Run != nil {
			err = e.job.Run(ctx, reporter)
		}
		e.events <- execEvent{kind: "done", err: err}
		close(e.events)
	}()

	return waitExecEvent(e.events)
}

func waitExecEvent(ch <-chan execEvent) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		if !ok {
			return execClosedMsg{}
		}
		return ev
	}
}

type channelReporter struct {
	ch chan<- execEvent
}

func (c channelReporter) Log(line string) {
	c.ch <- execEvent{kind: "log", line: line}
}

func (c channelReporter) BeginStep(index int) {
	c.ch <- execEvent{kind: "begin", index: index}
}

func (c channelReporter) CompleteStep(index int, status StepStatus, detail string) {
	c.ch <- execEvent{kind: "complete", index: index, status: status, detail: detail}
}

func (c channelReporter) WaitConfirm(ctx context.Context, message string) error {
	reply := make(chan error, 1)
	select {
	case c.ch <- execEvent{kind: "confirm", line: message, reply: reply}:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-reply:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *Execution) Update(msg tea.Msg) (*Execution, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		e.setSize(msg.Width, msg.Height)
		if e.confirmForm != nil {
			e.confirmForm = e.confirmForm.WithWidth(min(msg.Width-8, 60))
		}
		return e, nil
	case execEvent:
		if msg.kind == "confirm" {
			e.confirmMsg = msg.line
			e.confirmReply = msg.reply
			e.confirmValue = false
			e.confirmForm = huh.NewForm(
				huh.NewGroup(
					huh.NewConfirm().
						Title("Confirmação necessária").
						Description(msg.line).
						Affirmative("Continuar").
						Negative("Cancelar").
						Value(&e.confirmValue),
				),
			).
				WithTheme(huh.ThemeCharm()).
				WithShowHelp(true).
				WithWidth(min(e.width-8, 60))
			return e, e.confirmForm.Init()
		}
		e.applyEvent(msg)
		if msg.kind == "done" {
			return e, nil
		}
		return e, waitExecEvent(e.events)
	case execClosedMsg:
		if !e.progress.Done {
			e.progress.Finish()
		}
		return e, nil
	case tea.KeyMsg:
		if e.confirmForm != nil {
			return e.updateConfirm(msg)
		}
		switch msg.String() {
		case "up", "k":
			e.follow = false
			e.viewport.LineUp(1)
		case "down", "j":
			e.viewport.LineDown(1)
			if e.viewport.AtBottom() {
				e.follow = true
			}
		case "pgup":
			e.follow = false
			e.viewport.HalfViewUp()
		case "pgdown":
			e.viewport.HalfViewDown()
			if e.viewport.AtBottom() {
				e.follow = true
			}
		}
	}

	if e.confirmForm != nil {
		return e.updateConfirm(msg)
	}

	var cmd tea.Cmd
	e.viewport, cmd = e.viewport.Update(msg)
	return e, cmd
}

func (e *Execution) updateConfirm(msg tea.Msg) (*Execution, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		e.finishConfirm(errors.New("operação cancelada pelo usuário"))
		return e, waitExecEvent(e.events)
	}
	form, cmd := e.confirmForm.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		e.confirmForm = f
	}
	switch e.confirmForm.State {
	case huh.StateCompleted:
		if e.confirmValue {
			e.finishConfirm(nil)
		} else {
			e.finishConfirm(errors.New("operação cancelada pelo usuário"))
		}
		return e, waitExecEvent(e.events)
	case huh.StateAborted:
		e.finishConfirm(errors.New("operação cancelada pelo usuário"))
		return e, waitExecEvent(e.events)
	}
	return e, cmd
}

func (e *Execution) finishConfirm(err error) {
	if e.confirmReply != nil {
		e.confirmReply <- err
	}
	e.confirmReply = nil
	e.confirmForm = nil
	e.confirmMsg = ""
}

func (e *Execution) applyEvent(ev execEvent) {
	switch ev.kind {
	case "log":
		e.progress.AppendLog(ev.line)
		e.refreshLog()
	case "begin":
		e.progress.BeginStep(ev.index)
	case "complete":
		e.progress.CompleteStep(ev.index, ev.status, ev.detail)
	case "done":
		e.runErr = ev.err
		if ev.err != nil {
			e.progress.AppendLog("erro: " + ev.err.Error())
		}
		e.progress.Finish()
		e.refreshLog()
	}
}

func (e *Execution) refreshLog() {
	e.viewport.SetContent(strings.Join(e.progress.Logs, "\n"))
	if e.follow {
		e.viewport.GotoBottom()
	}
}

func (e *Execution) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(e.job.Title))
	b.WriteString("\n\n")
	b.WriteString(stepStyle.Render(e.progress.StepLabel()))
	b.WriteString("\n")
	b.WriteString(renderBar(e.progress.Percent(), 32))
	b.WriteString(fmt.Sprintf("  %d%%", int(e.progress.Percent()*100)))
	b.WriteString("\n\n")
	b.WriteString(mutedStyle.Render("Log"))
	b.WriteString("\n")
	b.WriteString(e.viewport.View())
	b.WriteString("\n")

	if e.confirmForm != nil {
		b.WriteString("\n")
		b.WriteString(e.confirmForm.View())
		b.WriteString("\n")
		b.WriteString(footerStyle.Render("Confirme para continuar  •  Esc cancela"))
		return boxStyle.Width(e.width - 2).Render(b.String())
	}

	if e.progress.Done {
		b.WriteString("\n")
		b.WriteString(titleStyle.Render("Resumo"))
		b.WriteString("\n")
		for _, line := range e.progress.SummaryLines() {
			b.WriteString(colorizeSummary(line))
			b.WriteString("\n")
		}
		if e.runErr != nil {
			b.WriteString(errorStyle.Render("Falha: " + e.runErr.Error()))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(footerStyle.Render("Enter/Esc volta ao menu  •  ↑↓ rola o log"))
	} else {
		b.WriteString("\n")
		b.WriteString(footerStyle.Render("Executando...  •  ↑↓ rola o log"))
	}

	return boxStyle.Width(e.width - 2).Render(b.String())
}

func renderBar(percent float64, width int) string {
	if width < 8 {
		width = 8
	}
	if percent < 0 {
		percent = 0
	}
	if percent > 1 {
		percent = 1
	}
	filled := int(percent*float64(width) + 0.5)
	if filled > width {
		filled = width
	}
	bar := strings.Repeat("=", filled) + strings.Repeat("-", width-filled)
	return lipgloss.NewStyle().Foreground(colorAccent).Render("[" + bar + "]")
}

func colorizeSummary(line string) string {
	switch {
	case strings.Contains(line, "— "+string(StatusOK)):
		return okStyle.Render(line)
	case strings.Contains(line, "— "+string(StatusSkipped)):
		return skipStyle.Render(line)
	case strings.Contains(line, "— "+string(StatusError)):
		return errorStyle.Render(line)
	default:
		return line
	}
}

func (e *Execution) stop() {
	if e == nil {
		return
	}
	if e.confirmReply != nil {
		select {
		case e.confirmReply <- context.Canceled:
		default:
		}
		e.confirmReply = nil
	}
	if e.cancel != nil {
		e.cancel()
	}
}
