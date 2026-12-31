package runner

import (
	"context"
	"runtime"
	"testing"
)

func TestRunStreamsStdoutAndStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("line streaming fixture uses a POSIX shell")
	}

	var got []Line
	err := Run(context.Background(), "sh", []string{"-c", "echo out-line; echo err-line 1>&2"}, Options{}, func(line Line) {
		got = append(got, line)
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var stdout, stderr []string
	for _, line := range got {
		switch line.Stream {
		case StreamStdout:
			stdout = append(stdout, line.Text)
		case StreamStderr:
			stderr = append(stderr, line.Text)
		}
	}
	if len(stdout) != 1 || stdout[0] != "out-line" {
		t.Fatalf("stdout lines: %#v", stdout)
	}
	if len(stderr) != 1 || stderr[0] != "err-line" {
		t.Fatalf("stderr lines: %#v", stderr)
	}
}

func TestRunChanDeliversLines(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("line streaming fixture uses a POSIX shell")
	}

	lines, errs := RunChan(context.Background(), "sh", []string{"-c", "echo one; echo two"}, Options{})
	var got []string
	for line := range lines {
		if line.Stream == StreamStdout {
			got = append(got, line.Text)
		}
	}
	if err := <-errs; err != nil {
		t.Fatalf("RunChan: %v", err)
	}
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("lines: %#v", got)
	}
}
