package tui

import (
	"fmt"
	"strings"
)

// StepStatus is the final or in-flight state of one execution step.
type StepStatus string

const (
	StatusPending StepStatus = ""
	StatusRunning StepStatus = "EM ANDAMENTO"
	StatusOK      StepStatus = "OK"
	StatusSkipped StepStatus = "PULADO"
	StatusError   StepStatus = "ERRO"
)

// Step is one unit of a multi-step job.
type Step struct {
	Name   string
	Status StepStatus
	Detail string
}

// Progress tracks the current step, logs and per-step results of a job.
type Progress struct {
	Title   string
	Steps   []Step
	Current int // 0-based index of the active step; -1 before start
	Logs    []string
	Done    bool
}

// NewProgress builds a progress model for the given step names.
func NewProgress(title string, stepNames []string) *Progress {
	steps := make([]Step, len(stepNames))
	for i, name := range stepNames {
		steps[i] = Step{Name: name, Status: StatusPending}
	}
	return &Progress{
		Title:   title,
		Steps:   steps,
		Current: -1,
	}
}

// Total is the number of steps.
func (p *Progress) Total() int {
	if p == nil {
		return 0
	}
	return len(p.Steps)
}

// BeginStep marks step index as the current running step.
func (p *Progress) BeginStep(index int) {
	if p == nil || index < 0 || index >= len(p.Steps) {
		return
	}
	p.Current = index
	p.Steps[index].Status = StatusRunning
}

// CompleteStep records the final status of a step.
func (p *Progress) CompleteStep(index int, status StepStatus, detail string) {
	if p == nil || index < 0 || index >= len(p.Steps) {
		return
	}
	switch status {
	case StatusOK, StatusSkipped, StatusError:
	default:
		status = StatusError
	}
	p.Current = index
	p.Steps[index].Status = status
	p.Steps[index].Detail = detail
}

// AppendLog adds a live log line.
func (p *Progress) AppendLog(line string) {
	if p == nil {
		return
	}
	p.Logs = append(p.Logs, line)
}

// Finish marks the job as complete.
func (p *Progress) Finish() {
	if p == nil {
		return
	}
	p.Done = true
}

// StepLabel returns the current step in the form "[2/6] nome".
func (p *Progress) StepLabel() string {
	if p == nil || p.Total() == 0 {
		return ""
	}
	if p.Current < 0 {
		return fmt.Sprintf("[0/%d] Aguardando início...", p.Total())
	}
	name := p.Steps[p.Current].Name
	return fmt.Sprintf("[%d/%d] %s", p.Current+1, p.Total(), name)
}

// CompletedCount is how many steps already have a final status.
func (p *Progress) CompletedCount() int {
	if p == nil {
		return 0
	}
	n := 0
	for _, step := range p.Steps {
		switch step.Status {
		case StatusOK, StatusSkipped, StatusError:
			n++
		}
	}
	return n
}

// Percent is the fraction of steps that already finished, from 0 to 1.
func (p *Progress) Percent() float64 {
	if p == nil || p.Total() == 0 {
		return 0
	}
	return float64(p.CompletedCount()) / float64(p.Total())
}

// SummaryLines returns one line per step with OK / PULADO / ERRO.
func (p *Progress) SummaryLines() []string {
	if p == nil {
		return nil
	}
	lines := make([]string, 0, len(p.Steps))
	for i, step := range p.Steps {
		status := step.Status
		if status == StatusPending || status == StatusRunning {
			status = StatusError
		}
		line := fmt.Sprintf("[%d/%d] %s — %s", i+1, len(p.Steps), step.Name, status)
		if step.Detail != "" {
			line += " (" + step.Detail + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

// SummaryText joins SummaryLines for display or tests.
func (p *Progress) SummaryText() string {
	return strings.Join(p.SummaryLines(), "\n")
}
