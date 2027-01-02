package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"prioriza-ops-cli/internal/runner"
)

const (
	// DefaultDownloadTimeout is the time allowed to fetch the release binary.
	// It is independent from DefaultTimeout, which only covers release metadata.
	DefaultDownloadTimeout = 2 * time.Minute
	maxDownloadBytes       = 64 << 20
	oldSuffix              = ".old"
	newSuffix              = ".new"
)

// RestartFunc starts the updated executable. Tests inject a fake so no process is spawned.
type RestartFunc func(exe string, args []string) error

// ExecutablePathFunc resolves the running binary. Tests inject a temp path.
type ExecutablePathFunc func() (string, error)

// StartupOptions configures the automatic update that runs before the main menu.
type StartupOptions struct {
	LocalVersion    string
	Checker         *Checker
	HTTPClient      HTTPDoer
	FS              FS
	GOOS            string
	GOARCH          string
	ExePath         string
	ExecutablePath  ExecutablePathFunc
	Args            []string
	CheckTimeout    time.Duration
	DownloadTimeout time.Duration
	Restart         RestartFunc
	Progress        func(string)
	BaseURL         string
}

// StartupResult is the outcome of the startup update attempt.
// Check, download, and hash failures never block opening the current version.
type StartupResult struct {
	SkippedDev             bool
	ContinuedWithoutUpdate bool
	Updated                bool
	RestartRequested       bool
	RestartError           error
	Cancelled              bool
	Err                    error
}

// MaybeAutoUpdate checks GitHub and, when a newer release is valid, swaps the binary.
// Development builds skip the check. Network and hash failures keep the current version.
func MaybeAutoUpdate(ctx context.Context, opts StartupOptions) StartupResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if IsDevVersion(opts.LocalVersion) {
		return StartupResult{SkippedDev: true, ContinuedWithoutUpdate: true}
	}
	if err := ctx.Err(); err != nil {
		return cancelledStartup(err)
	}

	report(opts.Progress, "Verificando atualizações...")

	checker := opts.Checker
	if checker == nil {
		checker = New(Options{
			HTTPClient: opts.HTTPClient,
			BaseURL:    opts.BaseURL,
			GOOS:       opts.GOOS,
			GOARCH:     opts.GOARCH,
			Timeout:    opts.CheckTimeout,
		})
	}

	result, err := checker.Check(ctx, opts.LocalVersion)
	if err != nil {
		return failedStartup(ctx, err)
	}
	if result == nil || !result.AutoUpdateRequired {
		return StartupResult{ContinuedWithoutUpdate: true}
	}

	exePath, err := resolveExePath(opts)
	if err != nil {
		return failedStartup(ctx, err)
	}

	report(opts.Progress, "Baixando atualização...")
	if err := downloadAndSwap(ctx, checker, result.Release, exePath, opts); err != nil {
		return failedStartup(ctx, err)
	}

	report(opts.Progress, "Reiniciando...")
	out := StartupResult{Updated: true, RestartRequested: true}
	if opts.Restart != nil {
		if err := opts.Restart(exePath, opts.Args); err != nil {
			out.RestartError = err
		}
	}
	return out
}

// RemoveLeftoverOld deletes <exe>.old after a successful start of the new binary.
func RemoveLeftoverOld(fs FS, exePath string) error {
	if strings.TrimSpace(exePath) == "" {
		return nil
	}
	fs = fsOrDefault(fs)
	oldPath := exePath + oldSuffix
	_, err := fs.Stat(oldPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("verificar %s: %w", oldPath, err)
	}
	if err := fs.Remove(oldPath); err != nil {
		return fmt.Errorf("remover %s: %w", oldPath, err)
	}
	return nil
}

// CurrentExecutable returns the resolved path of the running binary.
func CurrentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolver executável: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return exe, nil
	}
	return resolved, nil
}

func restartCommandArgs(args []string) []string {
	if len(args) > 1 {
		return append([]string(nil), args[1:]...)
	}
	return nil
}

func restartArgv(exe string, args []string) []string {
	return append([]string{exe}, restartCommandArgs(args)...)
}

func environWithoutElevationMarker(env []string) []string {
	prefix := runner.ElevationAttemptedEnv + "="
	out := make([]string, 0, len(env))
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			continue
		}
		out = append(out, item)
	}
	return out
}

// ApplyRelease downloads rel, verifies SHA-256, and swaps the executable using
// the same .new / .old rename flow as the startup auto-update.
func ApplyRelease(ctx context.Context, rel Release, opts StartupOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	checker := opts.Checker
	if checker == nil {
		checker = New(Options{
			HTTPClient: opts.HTTPClient,
			BaseURL:    opts.BaseURL,
			GOOS:       opts.GOOS,
			GOARCH:     opts.GOARCH,
			Timeout:    opts.CheckTimeout,
		})
	}
	exePath, err := resolveExePath(opts)
	if err != nil {
		return err
	}
	return downloadAndSwap(ctx, checker, rel, exePath, opts)
}

func downloadAndSwap(ctx context.Context, checker *Checker, rel Release, exePath string, opts StartupOptions) error {
	fs := fsOrDefault(opts.FS)
	client := opts.HTTPClient
	if client == nil && checker != nil {
		client = checker.httpClient
	}
	if client == nil {
		client = &http.Client{}
	}

	timeout := opts.DownloadTimeout
	if timeout <= 0 {
		timeout = DefaultDownloadTimeout
	}
	dlCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	newPath := exePath + newSuffix
	_ = fs.Remove(newPath)

	if err := downloadAsset(dlCtx, client, rel.Asset.DownloadURL, newPath, fs); err != nil {
		_ = fs.Remove(newPath)
		return err
	}

	sum, err := fileSHA256(fs, newPath)
	if err != nil {
		_ = fs.Remove(newPath)
		return err
	}
	if !strings.EqualFold(sum, rel.Asset.SHA256) {
		_ = fs.Remove(newPath)
		return fmt.Errorf("hash SHA-256 da atualização não confere")
	}

	if err := preserveMode(fs, exePath, newPath); err != nil {
		_ = fs.Remove(newPath)
		return err
	}

	// After this point the swap must finish even if the caller cancelled.
	if err := ctx.Err(); err != nil {
		_ = fs.Remove(newPath)
		return err
	}

	if err := swapExecutable(fs, exePath, newPath); err != nil {
		_ = fs.Remove(newPath)
		return err
	}
	return nil
}

func downloadAsset(ctx context.Context, client HTTPDoer, url, dest string, fs FS) error {
	if strings.TrimSpace(url) == "" {
		return fmt.Errorf("URL de download vazia")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("montar download da atualização: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/octet-stream")

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("baixar atualização: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("baixar atualização: HTTP %d", resp.StatusCode)
	}

	file, err := fs.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("criar arquivo temporário da atualização: %w", err)
	}

	written, copyErr := io.Copy(file, io.LimitReader(resp.Body, maxDownloadBytes+1))
	syncErr := file.Sync()
	closeErr := file.Close()
	if copyErr != nil {
		return fmt.Errorf("gravar atualização: %w", copyErr)
	}
	if written > maxDownloadBytes {
		return fmt.Errorf("atualização excede o tamanho máximo")
	}
	if syncErr != nil {
		return fmt.Errorf("sincronizar atualização: %w", syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("fechar arquivo da atualização: %w", closeErr)
	}
	return nil
}

func fileSHA256(fs FS, path string) (string, error) {
	file, err := fs.Open(path)
	if err != nil {
		return "", fmt.Errorf("abrir atualização para hash: %w", err)
	}
	defer file.Close()

	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", fmt.Errorf("calcular SHA-256 da atualização: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func preserveMode(fs FS, exePath, newPath string) error {
	info, err := fs.Stat(exePath)
	if err != nil {
		return fmt.Errorf("ler permissões do executável: %w", err)
	}
	mode := info.Mode().Perm()
	if mode == 0 {
		mode = 0o755
	}
	if mode&0o111 == 0 {
		mode |= 0o111
	}
	if err := fs.Chmod(newPath, mode); err != nil {
		return fmt.Errorf("ajustar permissões da atualização: %w", err)
	}
	return nil
}

// swapExecutable replaces the running binary using rename, which works on Windows
// because a running .exe cannot be overwritten in place.
func swapExecutable(fs FS, exePath, newPath string) error {
	oldPath := exePath + oldSuffix
	if err := clearLeftoverOld(fs, oldPath); err != nil {
		return err
	}
	if err := fs.Rename(exePath, oldPath); err != nil {
		return fmt.Errorf("renomear executável atual para %s: %w", oldPath, err)
	}
	if err := fs.Rename(newPath, exePath); err != nil {
		_ = fs.Rename(oldPath, exePath)
		return fmt.Errorf("ativar nova versão: %w", err)
	}
	return nil
}

func clearLeftoverOld(fs FS, oldPath string) error {
	_, err := fs.Stat(oldPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("verificar %s: %w", oldPath, err)
	}
	if err := fs.Remove(oldPath); err != nil {
		return fmt.Errorf("remover %s anterior: %w", oldPath, err)
	}
	return nil
}

func resolveExePath(opts StartupOptions) (string, error) {
	if strings.TrimSpace(opts.ExePath) != "" {
		return opts.ExePath, nil
	}
	if opts.ExecutablePath != nil {
		return opts.ExecutablePath()
	}
	return CurrentExecutable()
}

func report(progress func(string), status string) {
	if progress != nil {
		progress(status)
	}
}

func cancelledStartup(err error) StartupResult {
	return StartupResult{ContinuedWithoutUpdate: true, Cancelled: true, Err: err}
}

func failedStartup(ctx context.Context, err error) StartupResult {
	if ctx != nil && errors.Is(ctx.Err(), context.Canceled) {
		return cancelledStartup(err)
	}
	return StartupResult{ContinuedWithoutUpdate: true, Err: err}
}
