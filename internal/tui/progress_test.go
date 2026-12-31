package tui

import (
	"context"
	"strings"
	"testing"
)

func TestProgressStepLabel(t *testing.T) {
	p := NewProgress("Limpeza", []string{"um", "dois", "três", "quatro", "cinco", "seis"})
	p.BeginStep(1)
	got := p.StepLabel()
	if got != "[2/6] dois" {
		t.Fatalf("StepLabel = %q, want [2/6] dois", got)
	}
}

func TestProgressStatusesOKPuladoErro(t *testing.T) {
	p := NewProgress("Demo", []string{"a", "b", "c"})
	p.BeginStep(0)
	p.CompleteStep(0, StatusOK, "")
	p.BeginStep(1)
	p.CompleteStep(1, StatusSkipped, "arquivo em uso")
	p.BeginStep(2)
	p.CompleteStep(2, StatusError, "falhou")
	p.Finish()

	summary := p.SummaryText()
	for _, want := range []string{"OK", "PULADO", "ERRO"} {
		if !strings.Contains(summary, want) {
			t.Fatalf("summary missing %s:\n%s", want, summary)
		}
	}
	if p.Percent() != 1 {
		t.Fatalf("percent = %v, want 1", p.Percent())
	}
	if !p.Done {
		t.Fatal("progress should be done")
	}
}

func TestStubJobMarksStepsSkippedWithoutFakeSuccess(t *testing.T) {
	item := Tabs()[TabLimpeza].Items[0]
	job := StubJob(item)
	progress := NewProgress(job.Title, job.Steps)
	if err := RunJob(context.Background(), job, progress); err != nil {
		t.Fatalf("RunJob: %v", err)
	}
	if progress.Total() != 5 {
		t.Fatalf("cleanup stub steps = %d, want 5", progress.Total())
	}
	for i, step := range progress.Steps {
		if step.Status != StatusSkipped {
			t.Fatalf("step %d status = %q, want PULADO", i, step.Status)
		}
		if step.Status == StatusOK {
			t.Fatalf("stub must not fake success on step %d", i)
		}
	}
	if !strings.Contains(strings.Join(progress.Logs, "\n"), notImplementedDetail) {
		t.Fatal("stub log should mention ainda não implementado")
	}
}
