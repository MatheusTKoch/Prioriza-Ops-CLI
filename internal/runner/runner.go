package runner

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"sync"
)

const (
	StreamStdout = "stdout"
	StreamStderr = "stderr"
)

// Line is a single captured output line from a command.
type Line struct {
	Stream string
	Text   string
}

// LineHandler receives stdout/stderr lines as they are produced.
type LineHandler func(Line)

// Options control command execution.
type Options struct {
	Dir string
	Env []string
}

// Run executes name with args using CommandContext and streams output line by line.
func Run(ctx context.Context, name string, args []string, opts Options, onLine LineHandler) error {
	cmd := exec.CommandContext(ctx, name, args...)
	configureCmd(cmd)
	if opts.Dir != "" {
		cmd.Dir = opts.Dir
	}
	if opts.Env != nil {
		cmd.Env = opts.Env
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 2)
	scan := func(stream string, r io.Reader) {
		defer wg.Done()
		if err := scanLines(stream, r, onLine); err != nil {
			errCh <- err
		}
	}

	wg.Add(2)
	go scan(StreamStdout, stdout)
	go scan(StreamStderr, stderr)
	wg.Wait()
	close(errCh)

	waitErr := cmd.Wait()
	for scanErr := range errCh {
		if waitErr == nil {
			waitErr = scanErr
		}
	}
	if waitErr != nil {
		return fmt.Errorf("run %s: %w", name, waitErr)
	}
	return nil
}

// RunChan is like Run but delivers lines on the returned channel.
// The channel is closed when the command finishes. The returned error
// is available after the channel is closed, via the error channel.
func RunChan(ctx context.Context, name string, args []string, opts Options) (<-chan Line, <-chan error) {
	lines := make(chan Line, 32)
	errs := make(chan error, 1)

	go func() {
		defer close(lines)
		defer close(errs)
		err := Run(ctx, name, args, opts, func(line Line) {
			select {
			case lines <- line:
			case <-ctx.Done():
			}
		})
		errs <- err
	}()

	return lines, errs
}

func scanLines(stream string, r io.Reader, onLine LineHandler) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if onLine != nil {
			onLine(Line{Stream: stream, Text: scanner.Text()})
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read %s: %w", stream, err)
	}
	return nil
}
