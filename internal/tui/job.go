package tui

import (
	"context"
	"fmt"
)

const notImplementedDetail = "ainda não implementado"

// Reporter is the live callback surface that later etapas use to drive the execution view.
type Reporter interface {
	Log(line string)
	BeginStep(index int)
	CompleteStep(index int, status StepStatus, detail string)
}

// Confirmer pauses a running job until the operator confirms or cancels.
type Confirmer interface {
	WaitConfirm(ctx context.Context, message string) error
}

// Job is a named multi-step operation rendered by the realtime execution component.
type Job struct {
	Title string
	Steps []string
	Run   func(ctx context.Context, r Reporter) error
}

// StubJob wires a menu item to the execution view without running real Windows operations.
// Every step is marked PULADO with "ainda não implementado".
func StubJob(item MenuItem) Job {
	steps := item.Steps
	if len(steps) == 0 {
		steps = []string{item.Label}
	}
	title := item.Label
	return Job{
		Title: title,
		Steps: append([]string(nil), steps...),
		Run: func(ctx context.Context, r Reporter) error {
			for i, name := range steps {
				if err := ctx.Err(); err != nil {
					r.CompleteStep(i, StatusError, err.Error())
					return err
				}
				r.BeginStep(i)
				r.Log(fmt.Sprintf("[%d/%d] %s", i+1, len(steps), name))
				r.Log(notImplementedDetail)
				r.CompleteStep(i, StatusSkipped, notImplementedDetail)
			}
			return nil
		},
	}
}

type sliceReporter struct {
	progress *Progress
}

func (s sliceReporter) Log(line string) {
	s.progress.AppendLog(line)
}

func (s sliceReporter) BeginStep(index int) {
	s.progress.BeginStep(index)
}

func (s sliceReporter) CompleteStep(index int, status StepStatus, detail string) {
	s.progress.CompleteStep(index, status, detail)
}

func (s sliceReporter) WaitConfirm(context.Context, string) error {
	return nil
}

// RunJob executes job against progress. Used by tests and as a non-TTY helper.
func RunJob(ctx context.Context, job Job, progress *Progress) error {
	if progress == nil {
		progress = NewProgress(job.Title, job.Steps)
	}
	var err error
	if job.Run != nil {
		err = job.Run(ctx, sliceReporter{progress: progress})
	}
	progress.Finish()
	return err
}
