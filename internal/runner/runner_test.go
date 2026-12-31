package runner

import (
	"context"
	"fmt"
	"os"
	"testing"
)

func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	defer os.Exit(0)

	args := os.Args
	for i, arg := range args {
		if arg == "--" {
			args = args[i+1:]
			break
		}
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "missing helper args")
		os.Exit(2)
	}

	switch args[0] {
	case "stdout-stderr":
		fmt.Fprintln(os.Stdout, "out-line")
		fmt.Fprintln(os.Stderr, "err-line")
	case "two-lines":
		fmt.Fprintln(os.Stdout, "one")
		fmt.Fprintln(os.Stdout, "two")
	case "crlf":
		fmt.Fprint(os.Stdout, "alpha\r\nbeta\r\n")
	default:
		fmt.Fprintf(os.Stderr, "unknown helper mode %q\n", args[0])
		os.Exit(2)
	}
}

func helperCommand(mode string) (string, []string, Options) {
	return os.Args[0], []string{"-test.run=^TestHelperProcess$", "--", mode}, Options{
		Env: append(os.Environ(), "GO_WANT_HELPER_PROCESS=1"),
	}
}

func TestRunStreamsStdoutAndStderr(t *testing.T) {
	name, args, opts := helperCommand("stdout-stderr")

	var got []Line
	err := Run(context.Background(), name, args, opts, func(line Line) {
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
	name, args, opts := helperCommand("two-lines")

	lines, errs := RunChan(context.Background(), name, args, opts)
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

func TestRunStripsCRLFLineEndings(t *testing.T) {
	name, args, opts := helperCommand("crlf")

	var got []string
	err := Run(context.Background(), name, args, opts, func(line Line) {
		if line.Stream == StreamStdout {
			got = append(got, line.Text)
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(got) != 2 || got[0] != "alpha" || got[1] != "beta" {
		t.Fatalf("CRLF lines: %#v", got)
	}
}
