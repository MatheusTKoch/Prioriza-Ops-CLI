// Package job holds the live progress contract used by operational tasks.
package job

import "context"

// Status is the final state of one execution step.
type Status string

const (
	StatusOK      Status = "OK"
	StatusSkipped Status = "PULADO"
	StatusError   Status = "ERRO"
)

// Reporter is the live callback surface for multi-step jobs.
type Reporter interface {
	Log(line string)
	BeginStep(index int)
	CompleteStep(index int, status Status, detail string)
}

// Confirmer pauses a job until the operator confirms or cancels.
type Confirmer interface {
	WaitConfirm(ctx context.Context, message string) error
}

// NopReporter discards progress events. Useful as a fallback.
type NopReporter struct{}

func (NopReporter) Log(string)                                {}
func (NopReporter) BeginStep(int)                             {}
func (NopReporter) CompleteStep(int, Status, string)          {}
func (NopReporter) WaitConfirm(context.Context, string) error { return nil }

// RecordingReporter stores events for tests.
type RecordingReporter struct {
	Logs      []string
	Begins    []int
	Completed []CompletedStep
	Confirms  []string
	ConfirmFn func(message string) error
}

// CompletedStep is one CompleteStep call.
type CompletedStep struct {
	Index  int
	Status Status
	Detail string
}

func (r *RecordingReporter) Log(line string) {
	r.Logs = append(r.Logs, line)
}

func (r *RecordingReporter) BeginStep(index int) {
	r.Begins = append(r.Begins, index)
}

func (r *RecordingReporter) CompleteStep(index int, status Status, detail string) {
	r.Completed = append(r.Completed, CompletedStep{Index: index, Status: status, Detail: detail})
}

func (r *RecordingReporter) WaitConfirm(_ context.Context, message string) error {
	r.Confirms = append(r.Confirms, message)
	if r.ConfirmFn != nil {
		return r.ConfirmFn(message)
	}
	return nil
}
