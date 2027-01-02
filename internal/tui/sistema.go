package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/updater"
)

const recentLogLimit = 8

type versionCheckMsg struct {
	result *updater.Result
	err    error
}

type logFileInfo struct {
	Name    string
	ModTime time.Time
	Size    int64
}

func isSistemaItem(item MenuItem) bool {
	return item.ID == ItemSystemUpdate
}

func isConfigEditItem(item MenuItem) bool {
	return item.ID == ItemConfigEdit
}

func (m *Model) updateChecker() *updater.Checker {
	if m != nil && m.deps.UpdateChecker != nil {
		return m.deps.UpdateChecker
	}
	opts := updater.Options{}
	if m != nil {
		opts.HTTPClient = m.deps.UpdateHTTP
		opts.BaseURL = m.deps.UpdateBaseURL
		opts.GOOS = m.deps.UpdateGOOS
		opts.GOARCH = m.deps.UpdateGOARCH
		opts.Timeout = m.deps.UpdateTimeout
	}
	return updater.New(opts)
}

func (m *Model) checkRemoteVersion() tea.Cmd {
	if m == nil {
		return nil
	}
	m.sistemaChecking = true
	local := m.Version()
	checker := m.updateChecker()
	return func() tea.Msg {
		result, err := checker.Check(context.Background(), local)
		return versionCheckMsg{result: result, err: err}
	}
}

func (m *Model) applyVersionCheck(msg versionCheckMsg) {
	if m == nil {
		return
	}
	m.sistemaChecking = false
	m.sistemaCheck = msg.result
	m.sistemaCheckErr = msg.err
}

// FormatLocalVersion returns the Portuguese label for the running build.
func FormatLocalVersion(version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		version = "dev"
	}
	if updater.IsDevVersion(version) {
		return "Versão local: dev (build de desenvolvimento)"
	}
	return "Versão local: " + version
}

// FormatRemoteVersion describes the latest GitHub release, or why it is unavailable.
func FormatRemoteVersion(local string, result *updater.Result, err error) string {
	if err != nil {
		if errors.Is(err, updater.ErrNoRelease) {
			return "Versão remota: nenhuma release publicada foi encontrada."
		}
		return "Versão remota: não foi possível consultar a release (" + err.Error() + ")."
	}
	if result == nil || strings.TrimSpace(result.Release.Version) == "" {
		return "Versão remota: nenhuma release publicada foi encontrada."
	}
	remote := result.Release.Version
	line := "Versão remota: " + remote
	if updater.IsDevVersion(local) {
		return line + " (build dev não é atualizado automaticamente)"
	}
	cmp, cmpErr := updater.CompareVersions(local, remote)
	if cmpErr != nil {
		return line
	}
	switch {
	case cmp < 0:
		return line + " (atualização disponível)"
	case cmp == 0:
		return line + " (já está atualizado)"
	default:
		return line + " (versão local é mais recente)"
	}
}

// FormatReleaseNotes returns release notes when the check succeeded.
func FormatReleaseNotes(result *updater.Result, err error) string {
	if err != nil || result == nil {
		return ""
	}
	notes := strings.TrimSpace(result.Release.Notes)
	if notes == "" {
		return "Notas da release: sem notas disponíveis."
	}
	return "Notas da release:\n" + truncateNotes(notes, 12)
}

func truncateNotes(notes string, maxLines int) string {
	lines := strings.Split(notes, "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = append(lines[:maxLines], "...")
	}
	return strings.Join(lines, "\n")
}

// ListRecentLogs returns the most recently modified files in dir.
func ListRecentLogs(dir string, limit int) ([]logFileInfo, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("ler pasta de logs: %w", err)
	}

	files := make([]logFileInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, logFileInfo{
			Name:    entry.Name(),
			ModTime: info.ModTime(),
			Size:    info.Size(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].Name > files[j].Name
		}
		return files[i].ModTime.After(files[j].ModTime)
	})
	if limit > 0 && len(files) > limit {
		files = files[:limit]
	}
	return files, nil
}

// FormatRecentLogs renders the recent log list in Portuguese.
func FormatRecentLogs(dir string, limit int) string {
	files, err := ListRecentLogs(dir, limit)
	if err != nil {
		return "Logs recentes: " + err.Error()
	}
	if len(files) == 0 {
		return "Logs recentes: a pasta de logs está vazia."
	}
	var b strings.Builder
	b.WriteString("Logs recentes:")
	for _, file := range files {
		b.WriteString("\n  ")
		b.WriteString(file.Name)
		if !file.ModTime.IsZero() {
			b.WriteString("  ")
			b.WriteString(file.ModTime.Format("2006-01-02 15:04:05"))
		}
	}
	return b.String()
}

func (m *Model) sistemaView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Sistema / Configuração"))
	b.WriteString("\n\n")
	if warning := strings.TrimSpace(m.startupWarning); warning != "" {
		b.WriteString(skipStyle.Render(warning))
		b.WriteString("\n\n")
	}
	b.WriteString(FormatLocalVersion(m.Version()))
	b.WriteString("\n")
	if m.sistemaChecking {
		b.WriteString("Versão remota: consultando...")
	} else {
		b.WriteString(FormatRemoteVersion(m.Version(), m.sistemaCheck, m.sistemaCheckErr))
	}
	b.WriteString("\n")
	if notes := FormatReleaseNotes(m.sistemaCheck, m.sistemaCheckErr); notes != "" && !m.sistemaChecking {
		b.WriteString("\n")
		b.WriteString(notes)
		b.WriteString("\n")
	}
	if updater.IsDevVersion(m.Version()) {
		b.WriteString("\n")
		b.WriteString(mutedStyle.Render("Builds de desenvolvimento (dev) não são substituídas por uma release."))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	for i, item := range m.currentItems() {
		line := "  " + item.Label
		if i == m.itemIndex {
			line = itemSelectedStyle.Render("> " + item.Label)
		} else {
			line = itemStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(FormatRecentLogs(resolvedLogsPath(m.logsPath, m.dataDir), recentLogLimit))
	return boxStyle.Width(max(m.width-4, 36)).Render(strings.TrimRight(b.String(), "\n"))
}

// captureExePathBeforeSwap stores the running executable path before any rename.
// After a Linux swap, os.Executable() can point at <exe>.old, so reopen must keep this path.
func (m *Model) captureExePathBeforeSwap() string {
	if m == nil {
		return ""
	}
	if path := strings.TrimSpace(m.deps.UpdateExePath); path != "" {
		m.exePath = path
		return path
	}
	if path := strings.TrimSpace(m.exePath); path != "" {
		return path
	}
	exe, err := updater.CurrentExecutable()
	if err != nil {
		return ""
	}
	m.exePath = exe
	return exe
}

// reopenExecutablePath returns the path that was swapped, never a post-rename lookup.
func (m *Model) reopenExecutablePath() string {
	if m == nil {
		return ""
	}
	if path := strings.TrimSpace(m.deps.UpdateExePath); path != "" {
		return path
	}
	return strings.TrimSpace(m.exePath)
}

func (m *Model) updateOptions() updater.StartupOptions {
	opts := updater.StartupOptions{
		LocalVersion: m.Version(),
		Checker:      m.updateChecker(),
		HTTPClient:   m.deps.UpdateHTTP,
		FS:           m.deps.UpdateFS,
		GOOS:         m.deps.UpdateGOOS,
		GOARCH:       m.deps.UpdateGOARCH,
		ExePath:      m.captureExePathBeforeSwap(),
		Args:         m.deps.UpdateArgs,
		CheckTimeout: m.deps.UpdateTimeout,
		BaseURL:      m.deps.UpdateBaseURL,
	}
	return opts
}

func buildSistemaJob(item MenuItem, m *Model) Job {
	steps := item.Steps
	if len(steps) == 0 {
		steps = []string{item.Label}
	}
	applied := (*atomic.Bool)(nil)
	opts := updater.StartupOptions{LocalVersion: "dev"}
	if m != nil {
		applied = &m.updateApplied
		opts = m.updateOptions()
	}
	return Job{
		Title: item.Label,
		Steps: append([]string(nil), steps...),
		Run: func(ctx context.Context, r Reporter) error {
			if applied != nil {
				applied.Store(false)
			}
			opts.Progress = func(status string) {
				if r != nil {
					r.Log(status)
				}
			}

			r.BeginStep(0)
			r.Log("Versão local: " + opts.LocalVersion)
			result, err := updater.CheckAndApply(ctx, opts)
			if result.RefusedDev {
				r.CompleteStep(0, StatusError, err.Error())
				return err
			}
			if err != nil && result.Check == nil {
				r.CompleteStep(0, StatusError, err.Error())
				return err
			}
			remote := FormatRemoteVersion(opts.LocalVersion, result.Check, nil)
			r.Log(remote)
			if notes := FormatReleaseNotes(result.Check, nil); notes != "" {
				r.Log(notes)
			}
			r.CompleteStep(0, StatusOK, remote)

			if result.AlreadyCurrent {
				for i := 1; i < len(steps); i++ {
					r.BeginStep(i)
					r.CompleteStep(i, StatusSkipped, "já está na versão mais recente")
				}
				r.Log("A versão local já é a mais recente.")
				return nil
			}
			if err != nil {
				failAt := 1
				if result.Updated {
					failAt = len(steps) - 1
				}
				if failAt >= len(steps) {
					failAt = len(steps) - 1
				}
				r.BeginStep(failAt)
				r.CompleteStep(failAt, StatusError, err.Error())
				return err
			}

			r.BeginStep(1)
			r.CompleteStep(1, StatusOK, "download concluído")
			r.BeginStep(2)
			r.CompleteStep(2, StatusOK, "SHA-256 conferido")
			r.BeginStep(3)
			r.CompleteStep(3, StatusOK, "executável substituído")
			r.BeginStep(4)
			if applied != nil {
				applied.Store(true)
			}
			r.CompleteStep(4, StatusOK, "reabrindo o aplicativo")
			r.Log("Atualização aplicada. Reabrindo...")
			return nil
		},
	}
}

func (m *Model) reopenAfterUpdate() (tea.Model, tea.Cmd) {
	exe := m.reopenExecutablePath()
	if exe == "" {
		m.blockMsg = "A atualização foi aplicada, mas o caminho do executável original não está disponível para reabrir."
		m.screen = screenBlocked
		if m.exec != nil {
			m.exec.stop()
			m.exec = nil
		}
		return m, nil
	}
	if m.exec != nil {
		m.exec.stop()
		m.exec = nil
	}
	// Quit first so Bubble Tea restores the terminal. The new binary starts only
	// after p.Run returns, otherwise both processes fight over the same TTY.
	m.pendingRestart = true
	return m, tea.Quit
}

func (m *Model) finishPendingRestart() error {
	if m == nil || !m.pendingRestart {
		return nil
	}
	exe := m.reopenExecutablePath()
	if exe == "" {
		return fmt.Errorf("a atualização foi aplicada, mas o caminho do executável original não está disponível para reabrir")
	}
	args := m.deps.UpdateArgs
	if len(args) == 0 {
		args = os.Args
	}
	restart := m.deps.UpdateRestart
	if restart == nil {
		restart = updater.RestartProcess
	}
	if err := restart(exe, args); err != nil {
		return fmt.Errorf("a atualização foi aplicada, mas não foi possível reabrir: %w", err)
	}
	return nil
}

func resolvedLogsPath(logsPath, dataDir string) string {
	if strings.TrimSpace(logsPath) != "" {
		return logsPath
	}
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	return filepath.Join(dataDir, config.DefaultLogsDir)
}
