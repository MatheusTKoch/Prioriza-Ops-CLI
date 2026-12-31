// Package winops runs Windows operational commands behind interfaces so Linux tests can fake them.
package winops

import (
	"context"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"prioriza-ops-cli/internal/runner"
)

// Options control command execution.
type Options struct {
	Dir string
	Env []string
}

// Result is captured command output.
type Result struct {
	Stdout string
	Stderr string
}

// Commander executes an external command and captures its output.
type Commander interface {
	Run(ctx context.Context, name string, args []string, opts Options) (Result, error)
}

// PortChecker reports whether a TCP port is accepting connections.
type PortChecker interface {
	Listening(host string, port int) error
}

// OSCommander runs real processes through the shared runner.
type OSCommander struct{}

func (OSCommander) Run(ctx context.Context, name string, args []string, opts Options) (Result, error) {
	var stdout, stderr strings.Builder
	err := runner.Run(ctx, name, args, runner.Options{Dir: opts.Dir, Env: opts.Env}, func(line runner.Line) {
		switch line.Stream {
		case runner.StreamStderr:
			if stderr.Len() > 0 {
				stderr.WriteByte('\n')
			}
			stderr.WriteString(line.Text)
		default:
			if stdout.Len() > 0 {
				stdout.WriteByte('\n')
			}
			stdout.WriteString(line.Text)
		}
	})
	return Result{Stdout: stdout.String(), Stderr: stderr.String()}, err
}

// TCPPortChecker dials host:port.
type TCPPortChecker struct {
	Timeout time.Duration
}

func (c TCPPortChecker) Listening(host string, port int) error {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	if host == "" {
		host = "127.0.0.1"
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		return fmt.Errorf("porta %d não está escutando: %w", port, err)
	}
	_ = conn.Close()
	return nil
}

// Call is one recorded command invocation.
type Call struct {
	Name string
	Args []string
	Dir  string
	Env  []string
}

// FakeCommander records calls and returns scripted results.
type FakeCommander struct {
	mu      sync.Mutex
	Calls   []Call
	Handler func(name string, args []string, opts Options) (Result, error)
}

func (f *FakeCommander) Run(_ context.Context, name string, args []string, opts Options) (Result, error) {
	f.mu.Lock()
	copied := append([]string(nil), args...)
	copiedEnv := append([]string(nil), opts.Env...)
	f.Calls = append(f.Calls, Call{Name: name, Args: copied, Dir: opts.Dir, Env: copiedEnv})
	handler := f.Handler
	f.mu.Unlock()
	if handler != nil {
		return handler(name, args, opts)
	}
	return Result{}, nil
}

// Snapshot returns a copy of recorded calls.
func (f *FakeCommander) Snapshot() []Call {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]Call, len(f.Calls))
	copy(out, f.Calls)
	return out
}

// FakePortChecker succeeds or fails on demand.
type FakePortChecker struct {
	Err error
}

func (f FakePortChecker) Listening(string, int) error {
	return f.Err
}

// Combined joins stdout and stderr for logs.
func Combined(res Result) string {
	switch {
	case res.Stdout != "" && res.Stderr != "":
		return res.Stdout + "\n" + res.Stderr
	case res.Stderr != "":
		return res.Stderr
	default:
		return res.Stdout
	}
}

// StripQuotes removes surrounding and embedded double quotes from a path.
func StripQuotes(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), `"`, "")
}

// CleanPath strips quotes and normalizes `/` and `\` to the current OS separator.
// Empty input stays empty so callers can keep applying defaults.
func CleanPath(s string) string {
	s = strings.TrimSpace(StripQuotes(s))
	if s == "" {
		return ""
	}
	return filepath.Clean(filepath.FromSlash(strings.ReplaceAll(s, `\`, `/`)))
}

// IsAbsPath reports whether path is absolute on Unix, a Windows drive path, or a UNC path.
// Windows drive and UNC forms are recognized even when the process is running on Linux.
func IsAbsPath(path string) bool {
	path = strings.TrimSpace(StripQuotes(path))
	if path == "" {
		return false
	}
	if filepath.IsAbs(path) {
		return true
	}
	if len(path) >= 3 && isDriveLetter(path[0]) && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
		return true
	}
	return strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, `//`)
}

func isDriveLetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// BaseName returns the last path element, accepting both `/` and `\`.
func BaseName(path string) string {
	path = strings.TrimRight(CleanPath(path), `/\`)
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}

// UserTempDir returns the user temporary folder: TEMP, then TMP, then os.TempDir.
func UserTempDir() string {
	for _, key := range []string{"TEMP", "TMP"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return os.TempDir()
}

// FileExists reports whether path exists.
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// DirExists reports whether path is an existing directory.
func DirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// CleanDirFiles recursively removes files under root. Directories are kept.
// Remove errors (arquivo em uso, permissão) increment failed and the walk continues.
func CleanDirFiles(root string, remove func(string) error, onAccessError, onRemoveError func(path string, err error)) (removed, failed int) {
	if root == "" || !DirExists(root) {
		return 0, 0
	}
	if remove == nil {
		remove = os.Remove
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			failed++
			if onAccessError != nil {
				onAccessError(path, err)
			}
			return nil
		}
		if path == root || d.IsDir() {
			return nil
		}
		if rmErr := remove(path); rmErr != nil {
			failed++
			if onRemoveError != nil {
				onRemoveError(path, rmErr)
			}
			return nil
		}
		removed++
		return nil
	})
	return removed, failed
}

// ResolveOpenSSL looks for openssl.exe in certDir first, then falls back to configPath.
func ResolveOpenSSL(certDir, configPath string) (string, error) {
	if certDir != "" {
		candidate := filepath.Join(certDir, "openssl.exe")
		if FileExists(candidate) {
			return candidate, nil
		}
		// Also accept a bare openssl binary next to the certificate (Linux tests / local OpenSSL).
		candidate = filepath.Join(certDir, "openssl")
		if FileExists(candidate) {
			return candidate, nil
		}
	}
	if configPath == "" {
		return "", fmt.Errorf("openssl.exe não encontrado na pasta do certificado e nenhum caminho padrão foi configurado")
	}
	if DirExists(configPath) {
		exe := filepath.Join(configPath, "openssl.exe")
		if FileExists(exe) {
			return exe, nil
		}
		bare := filepath.Join(configPath, "openssl")
		if FileExists(bare) {
			return bare, nil
		}
	}
	if FileExists(configPath) {
		return configPath, nil
	}
	return "", fmt.Errorf("openssl.exe não encontrado. Procurei em %q e no caminho configurado %q", certDir, configPath)
}

// ResolveOpenSSLInput accepts a directory or an executable path from the operator.
func ResolveOpenSSLInput(certDir, userPath, configPath string) (string, error) {
	if certDir != "" {
		if found, err := ResolveOpenSSL(certDir, ""); err == nil {
			return found, nil
		}
	}
	userPath = CleanPath(userPath)
	if userPath != "" {
		if DirExists(userPath) {
			return ResolveOpenSSL(userPath, "")
		}
		if FileExists(userPath) {
			return userPath, nil
		}
		return "", fmt.Errorf("OpenSSL informado não encontrado: %s", userPath)
	}
	return ResolveOpenSSL("", configPath)
}

// RedactSecrets replaces known secret values in text.
func RedactSecrets(text string, secrets ...string) string {
	out := text
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		out = strings.ReplaceAll(out, secret, "***")
		out = strings.ReplaceAll(out, "pass:"+secret, "pass:***")
	}
	return out
}

// ResolveTool looks for name.exe in dir, then a bare name. Missing tools still
// return the .exe path so callers can report a clear error.
func ResolveTool(dir, name string) string {
	exe := filepath.Join(dir, name+".exe")
	if FileExists(exe) {
		return exe
	}
	bare := filepath.Join(dir, name)
	if FileExists(bare) {
		return bare
	}
	return exe
}

// ToolExists reports whether name.exe or name is present in dir.
func ToolExists(dir, name string) bool {
	return FileExists(filepath.Join(dir, name+".exe")) || FileExists(filepath.Join(dir, name))
}

// EnvironWith returns the current process environment plus extra KEY=VALUE pairs.
func EnvironWith(extra ...string) []string {
	return append(os.Environ(), extra...)
}

// RedactPassArgs copies args and masks pass: / passin / passout / Firebird password values.
func RedactPassArgs(args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, arg := range out {
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, "pass:") {
			out[i] = "pass:***"
			continue
		}
		if i+1 < len(out) {
			switch lower {
			case "-passin", "-passout":
				out[i+1] = "pass:***"
			case "-pass", "-password":
				out[i+1] = "***"
			}
		}
	}
	return out
}

// FormatCmd builds a log-safe command line.
func FormatCmd(name string, args []string) string {
	safe := RedactPassArgs(args)
	parts := append([]string{name}, safe...)
	return strings.Join(parts, " ")
}
