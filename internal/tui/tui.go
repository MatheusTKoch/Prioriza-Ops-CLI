// Package tui implements the interactive terminal interface for Prioriza Ops CLI.
package tui

import (
	"path/filepath"
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/runner"
	"prioriza-ops-cli/internal/updater"
)

type screen int

const (
	screenMenu screen = iota
	screenPassword
	screenBlocked
	screenPrompt
	screenConfirm
	screenConfig
	screenExec
)

// Model is the Bubble Tea application shell.
type Model struct {
	cfg *config.Config

	tabs       []Tab
	tabIndex   int
	itemIndex  int
	prevTab    int
	pendingTab int
	unlocked   bool

	screen      screen
	width       int
	height      int
	blockMsg    string
	passwordErr string

	passwordValue string
	form          *huh.Form
	exec          *Execution

	logsPath     string
	dataDir      string
	exeDir       string
	exePath      string
	version      string
	deps         RuntimeDeps
	promptKind   string
	promptErr    string
	pending      MenuItem
	inputs       jobInputs
	confirmErr   string
	confirmTyped string
	configDraft  configFormValues
	configErr    string
	configSaved  bool

	sistemaChecking bool
	sistemaCheck    *updater.Result
	sistemaCheckErr error
	updateApplied   atomic.Bool
	pendingRestart  bool
	startupWarning  string
}

// NewModel builds the TUI model from the loaded config.
func NewModel(cfg *config.Config) *Model {
	if cfg == nil {
		def := config.Default()
		cfg = &def
	}
	logsPath := ""
	dataDir := ""
	exeDir := ""
	exePath := ""
	if dir, err := config.UserDataDir(); err == nil {
		dataDir = dir
		logsPath = cfg.LogsPath(dir)
	}
	if exe, err := updater.CurrentExecutable(); err == nil {
		exePath = exe
		exeDir = filepath.Dir(exe)
	} else if dir, err := config.ExecutableDir(); err == nil {
		exeDir = dir
	}
	deps := defaultDeps()
	deps.ExeDir = exeDir
	return &Model{
		cfg:      cfg,
		tabs:     Tabs(),
		tabIndex: TabBancos,
		screen:   screenMenu,
		width:    80,
		height:   24,
		prevTab:  TabBancos,
		logsPath: logsPath,
		dataDir:  dataDir,
		exeDir:   exeDir,
		exePath:  exePath,
		version:  "dev",
		deps:     deps,
	}
}

// Version returns the application version stored on the model.
func (m *Model) Version() string {
	if m == nil || m.version == "" {
		return "dev"
	}
	return m.version
}

// Run starts the interactive TUI.
func Run(cfg *config.Config, version, startupWarning string) error {
	m := NewModel(cfg)
	if version != "" {
		m.version = version
	}
	m.startupWarning = strings.TrimSpace(startupWarning)
	p := tea.NewProgram(m, tea.WithAltScreen())
	final, err := p.Run()
	if model, ok := final.(*Model); ok {
		if restartErr := model.finishPendingRestart(); restartErr != nil {
			return restartErr
		}
	}
	return err
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case versionCheckMsg:
		m.applyVersionCheck(msg)
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.exec != nil {
			m.exec.setSize(msg.Width, msg.Height)
		}
		if m.form != nil {
			m.form = m.form.WithWidth(min(msg.Width-8, 60))
			form, cmd := m.form.Update(msg)
			if f, ok := form.(*huh.Form); ok {
				m.form = f
			}
			if m.screen == screenPassword || m.screen == screenPrompt || m.screen == screenConfirm || m.screen == screenConfig {
				return m, cmd
			}
		}
		if m.screen == screenExec && m.exec != nil {
			updated, cmd := m.exec.Update(msg)
			m.exec = updated
			if m.exec != nil && m.exec.Done() && m.updateApplied.Load() {
				return m.reopenAfterUpdate()
			}
			return m, cmd
		}
		return m, nil
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			if m.exec != nil {
				m.exec.stop()
			}
			return m, tea.Quit
		}
	}

	switch m.screen {
	case screenPassword:
		return m.updatePassword(msg)
	case screenBlocked:
		return m.updateBlocked(msg)
	case screenPrompt:
		return m.updatePrompt(msg)
	case screenConfirm:
		return m.updateConfirmName(msg)
	case screenConfig:
		return m.updateConfigForm(msg)
	case screenExec:
		return m.updateExec(msg)
	default:
		return m.updateMenu(msg)
	}
}

func (m *Model) updateMenu(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}

	switch key.String() {
	case "q":
		return m, tea.Quit
	case "tab", "right":
		return m, m.moveTab(1)
	case "shift+tab", "left":
		return m, m.moveTab(-1)
	case "up", "k":
		m.moveItem(-1)
	case "down", "j":
		m.moveItem(1)
	case "enter":
		return m.activate()
	}
	return m, nil
}

func (m *Model) updatePassword(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		m.closePassword(false)
		return m, nil
	}
	if m.form == nil {
		m.closePassword(false)
		return m, nil
	}

	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		m.applyPasswordAttempt(m.passwordValue)
		if m.screen == screenPassword {
			return m, m.openPasswordForm()
		}
		return m, nil
	case huh.StateAborted:
		m.closePassword(false)
		return m, nil
	}
	return m, cmd
}

func (m *Model) updateBlocked(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "enter", "esc", "q":
			m.screen = screenMenu
			m.blockMsg = ""
		}
	}
	return m, nil
}

func (m *Model) updateExec(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.exec == nil {
		m.screen = screenMenu
		return m, nil
	}

	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc", "enter":
			if m.exec.Done() {
				if m.updateApplied.Load() {
					return m.reopenAfterUpdate()
				}
				m.exec.stop()
				m.exec = nil
				m.screen = screenMenu
				return m, nil
			}
			if m.exec.confirmForm == nil {
				return m, nil
			}
		}
	}

	updated, cmd := m.exec.Update(msg)
	m.exec = updated
	if m.exec != nil && m.exec.Done() && m.updateApplied.Load() {
		return m.reopenAfterUpdate()
	}
	return m, cmd
}

func (m *Model) moveTab(delta int) tea.Cmd {
	if len(m.tabs) == 0 {
		return nil
	}
	next := (m.tabIndex + delta + len(m.tabs)) % len(m.tabs)
	return m.selectTab(next)
}

func (m *Model) selectTab(index int) tea.Cmd {
	if index < 0 || index >= len(m.tabs) {
		return nil
	}
	if m.tabs[index].PasswordProtected && !m.unlocked {
		m.pendingTab = index
		m.prevTab = m.tabIndex
		m.passwordErr = ""
		m.screen = screenPassword
		return m.openPasswordForm()
	}
	m.tabIndex = index
	m.itemIndex = 0
	if index == TabSistema {
		return m.checkRemoteVersion()
	}
	return nil
}

func (m *Model) moveItem(delta int) {
	items := m.currentItems()
	if len(items) == 0 {
		m.itemIndex = 0
		return
	}
	m.itemIndex = (m.itemIndex + delta + len(items)) % len(items)
}

func (m *Model) activate() (tea.Model, tea.Cmd) {
	tab := m.currentTab()
	if tab.PasswordProtected && !m.unlocked {
		m.pendingTab = m.tabIndex
		m.prevTab = m.tabIndex
		m.screen = screenPassword
		return m, m.openPasswordForm()
	}

	items := m.currentItems()
	if len(items) == 0 {
		return m, nil
	}
	if m.itemIndex < 0 || m.itemIndex >= len(items) {
		m.itemIndex = 0
	}
	item := items[m.itemIndex]
	requiresAdmin := item.RequiresAdmin
	// Linux IsAdmin is euid==0. These Windows-only actions must report that
	// they only work on Windows instead of hitting the Admin block.
	if isLimpezaPerfItem(item) && hostGOOS(m.deps) != "windows" {
		requiresAdmin = false
	}
	if err := CheckAdminGate(requiresAdmin); err != nil {
		m.blockMsg = err.Error()
		m.screen = screenBlocked
		return m, nil
	}

	m.pending = item
	m.inputs = jobInputs{}
	if item.ID == "certs-pfx-csr" {
		m.openPrompt(promptCertMenu)
		return m, m.form.Init()
	}
	if item.ID == "monitor" {
		m.openPrompt(promptMonitor)
		return m, m.form.Init()
	}
	if item.ID == "sicoob-boleto" {
		m.openPrompt(promptSicoob)
		return m, m.form.Init()
	}
	if isBancosItem(item) {
		m.openPrompt(item.ID)
		return m, m.form.Init()
	}
	if isCleanupItem(item) {
		m.openPrompt(promptCleanup)
		return m, m.form.Init()
	}
	if isConfigEditItem(item) {
		return m.openConfigForm()
	}
	if isSistemaItem(item) {
		if updater.IsDevVersion(m.Version()) {
			m.blockMsg = "Builds de desenvolvimento (dev) não são atualizadas. O binário local não será substituído por uma release."
			m.screen = screenBlocked
			return m, nil
		}
		m.captureExePathBeforeSwap()
		return m.startJob(item)
	}

	return m.startJob(item)
}

func (m *Model) startJob(item MenuItem) (tea.Model, tea.Cmd) {
	var job Job
	cfg := config.Default()
	if m.cfg != nil {
		cfg = *m.cfg
	}
	switch {
	case isUtilitariosItem(item):
		job = buildUtilJob(item, cfg, m.deps, m.inputs, m.logsPath)
	case isBancosItem(item):
		job = buildBancosJob(item, cfg, m.deps, m.inputs, m.logsPath, m.exeDir)
	case isCleanupItem(item):
		job = buildCleanupJob(item, cfg, m.deps, m.inputs, m.logsPath)
	case isLimpezaPerfItem(item):
		job = buildLimpezaPerfJob(item, m.deps, m.logsPath)
	case isSistemaItem(item):
		job = buildSistemaJob(item, m)
	default:
		job = StubJob(item)
	}
	m.exec = NewExecution(job)
	m.exec.setSize(m.width, m.height)
	m.screen = screenExec
	m.form = nil
	return m, m.exec.Init()
}

func (m *Model) updatePrompt(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		m.form = nil
		m.promptKind = ""
		m.promptErr = ""
		m.screen = screenMenu
		return m, nil
	}
	if m.form == nil {
		m.screen = screenMenu
		return m, nil
	}

	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		if err := m.finishPrompt(); err != nil {
			if err == errPromptContinue {
				return m, m.form.Init()
			}
			m.promptErr = err.Error()
			m.form = m.buildPromptForm(m.promptKind)
			return m, m.form.Init()
		}
		m.promptKind = ""
		if isDestructiveBancos(m.pending) {
			m.confirmErr = ""
			return m.openConfirmName()
		}
		return m.startJob(m.pending)
	case huh.StateAborted:
		m.form = nil
		m.promptKind = ""
		m.screen = screenMenu
		return m, nil
	}
	return m, cmd
}

func (m *Model) openPasswordForm() tea.Cmd {
	m.passwordValue = ""
	m.form = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Senha").
				Description("Digite a senha da aba Utilitários Prioriza.").
				EchoMode(huh.EchoModePassword).
				Value(&m.passwordValue),
		),
	).
		WithTheme(huh.ThemeCharm()).
		WithShowHelp(true).
		WithWidth(min(m.width-8, 60))
	m.screen = screenPassword
	return m.form.Init()
}

func (m *Model) applyPasswordAttempt(password string) {
	hash := ""
	if m.cfg != nil {
		hash = m.cfg.TabPasswordHash
	}
	if ValidateTabPassword(password, hash) {
		m.unlocked = true
		m.passwordErr = ""
		m.passwordValue = ""
		m.form = nil
		m.tabIndex = m.pendingTab
		m.itemIndex = 0
		m.screen = screenMenu
		return
	}
	m.unlocked = false
	m.passwordErr = "Senha incorreta. A aba Utilitários Prioriza permanece bloqueada."
	m.passwordValue = ""
	m.screen = screenPassword
}

func (m *Model) closePassword(success bool) {
	m.form = nil
	m.passwordValue = ""
	if success {
		m.unlocked = true
		m.tabIndex = m.pendingTab
		m.itemIndex = 0
	} else if m.tabs[m.tabIndex].PasswordProtected && !m.unlocked {
		m.tabIndex = m.prevTab
		if m.tabs[m.tabIndex].PasswordProtected {
			m.tabIndex = TabBancos
		}
	}
	m.screen = screenMenu
}

func (m *Model) currentTab() Tab {
	if m.tabIndex < 0 || m.tabIndex >= len(m.tabs) {
		return Tab{}
	}
	return m.tabs[m.tabIndex]
}

func (m *Model) currentItems() []MenuItem {
	tab := m.currentTab()
	if tab.PasswordProtected && !m.unlocked {
		return nil
	}
	return tab.Items
}

func (m *Model) View() string {
	header := m.headerView()
	tabs := m.tabsView()
	var body string
	switch m.screen {
	case screenPassword:
		body = m.passwordView()
	case screenBlocked:
		body = m.blockedView()
	case screenPrompt:
		body = m.promptView()
	case screenConfirm:
		body = m.confirmNameView()
	case screenConfig:
		body = m.configFormView()
	case screenExec:
		if m.exec != nil {
			body = m.exec.View()
		}
	default:
		body = m.menuView()
	}
	footer := footerStyle.Render("Tab/←→ abas   ↑↓ itens   Enter selecionar   Esc voltar   q sair")
	return lipgloss.JoinVertical(lipgloss.Left, header, tabs, "", body, "", footer)
}

func (m *Model) headerView() string {
	admin := "não"
	if runner.IsAdmin() {
		admin = "sim"
	}
	title := titleStyle.Render("Prioriza Ops CLI")
	meta := mutedStyle.Render("Admin: " + admin)
	gap := m.width - lipgloss.Width(title) - lipgloss.Width(meta)
	if gap < 1 {
		gap = 1
	}
	return title + strings.Repeat(" ", gap) + meta
}

func (m *Model) tabsView() string {
	parts := make([]string, 0, len(m.tabs))
	for i, tab := range m.tabs {
		label := tab.Title
		if tab.PasswordProtected && !m.unlocked {
			label += " [bloqueada]"
		}
		if i == m.tabIndex && m.screen != screenPassword {
			parts = append(parts, tabActiveStyle.Render(label))
		} else if i == m.pendingTab && m.screen == screenPassword {
			parts = append(parts, tabActiveStyle.Render(label))
		} else {
			parts = append(parts, tabInactiveStyle.Render(label))
		}
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m *Model) menuView() string {
	tab := m.currentTab()
	if tab.PasswordProtected && !m.unlocked {
		return boxStyle.Width(max(m.width-4, 36)).Render(
			"Aba protegida por senha.\nPressione Enter para informar a senha.",
		)
	}
	if m.tabIndex == TabSistema {
		return m.sistemaView()
	}

	var b strings.Builder
	b.WriteString(titleStyle.Render(tab.Title))
	b.WriteString("\n\n")
	if warning := strings.TrimSpace(m.startupWarning); warning != "" {
		b.WriteString(skipStyle.Render(warning))
		b.WriteString("\n\n")
	}
	for i, item := range tab.Items {
		line := "  " + item.Label
		if i == m.itemIndex {
			line = itemSelectedStyle.Render("> " + item.Label)
		} else {
			line = itemStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return boxStyle.Width(max(m.width-4, 36)).Render(strings.TrimRight(b.String(), "\n"))
}

func (m *Model) passwordView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Utilitários Prioriza"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Esta aba é protegida. A senha não é exibida."))
	b.WriteString("\n\n")
	if m.form != nil {
		b.WriteString(m.form.View())
	}
	if m.passwordErr != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render(m.passwordErr))
	}
	b.WriteString("\n")
	b.WriteString(footerStyle.Render("Enter confirma   Esc cancela"))
	return boxStyle.Width(max(m.width-4, 36)).Render(b.String())
}

func (m *Model) promptView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.pending.Label))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Informe os dados desta execução. Senhas não são exibidas."))
	b.WriteString("\n\n")
	if m.form != nil {
		b.WriteString(m.form.View())
	}
	if m.promptErr != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render(m.promptErr))
	}
	b.WriteString("\n")
	b.WriteString(footerStyle.Render("Enter confirma   Esc cancela"))
	return boxStyle.Width(max(m.width-4, 36)).Render(b.String())
}

func (m *Model) openConfirmName() (tea.Model, tea.Cmd) {
	m.confirmTyped = ""
	m.screen = screenConfirm
	expected := bancosConfirmExpected(m.pending, m.inputs)
	m.form = huh.NewForm(
		huh.NewGroup(
			huh.NewNote().
				Title("Operação destrutiva").
				Description(bancosWarning(m.pending, m.inputs)),
			huh.NewInput().
				Title("Digite o nome para confirmar").
				Description("Esperado: "+expected).
				Value(&m.confirmTyped),
		),
	).
		WithTheme(huh.ThemeCharm()).
		WithShowHelp(true).
		WithWidth(min(m.width-8, 60))
	return m, m.form.Init()
}

func (m *Model) updateConfirmName(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		m.form = nil
		m.confirmTyped = ""
		m.confirmErr = ""
		m.screen = screenMenu
		return m, nil
	}
	if m.form == nil {
		m.screen = screenMenu
		return m, nil
	}

	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		expected := bancosConfirmExpected(m.pending, m.inputs)
		if strings.TrimSpace(m.confirmTyped) != expected {
			m.confirmErr = "Nome digitado não confere. A operação não foi iniciada."
			m.confirmTyped = ""
			return m.openConfirmName()
		}
		m.inputs.ConfirmName = strings.TrimSpace(m.confirmTyped)
		m.form = nil
		m.confirmErr = ""
		return m.startJob(m.pending)
	case huh.StateAborted:
		m.form = nil
		m.confirmTyped = ""
		m.screen = screenMenu
		return m, nil
	}
	return m, cmd
}

func (m *Model) confirmNameView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.pending.Label))
	b.WriteString("\n")
	b.WriteString(errorStyle.Render("Confirmação obrigatória antes de executar."))
	b.WriteString("\n\n")
	if m.form != nil {
		b.WriteString(m.form.View())
	}
	if m.confirmErr != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render(m.confirmErr))
	}
	b.WriteString("\n")
	b.WriteString(footerStyle.Render("Enter confirma   Esc cancela"))
	return boxStyle.Width(max(m.width-4, 36)).Render(b.String())
}

func (m *Model) blockedView() string {
	msg := m.blockMsg
	if msg == "" {
		msg = ErrAdminRequired.Error()
	}
	body := errorStyle.Render("Ação bloqueada") + "\n\n" + msg + "\n\n" + footerStyle.Render("Enter/Esc volta ao menu")
	return boxStyle.Width(max(m.width-4, 36)).Render(body)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
