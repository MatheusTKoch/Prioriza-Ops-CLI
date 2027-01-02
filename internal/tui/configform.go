package tui

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/winops"
)

// configFormValues holds the editable fields shown by Editar configuração.
// The Utilitários tab password hash is not part of this form.
type configFormValues struct {
	PGBin          string
	PGData         string
	PGService      string
	PGHost         string
	PGPort         string
	PGUser         string
	PGPassword     string
	PGBackupDB     string
	PGRestoreDB    string
	FBBin          string
	FBDataDir      string
	FBUser         string
	FBPassword     string
	FBDatabase     string
	OpenSSL        string
	PriorizaExeDir string
	SQLBackupDir   string
	MonitorService string
	Integrators    string
	LogsDir        string
	ConfirmSave    bool
}

func configFormValuesFrom(cfg config.Config) configFormValues {
	return configFormValues{
		PGBin:          cfg.Postgres.Bin,
		PGData:         cfg.Postgres.Data,
		PGService:      cfg.Postgres.Service,
		PGHost:         cfg.Postgres.Host,
		PGPort:         strconv.Itoa(cfg.Postgres.Port),
		PGUser:         cfg.Postgres.User,
		PGPassword:     cfg.Postgres.Password,
		PGBackupDB:     cfg.Postgres.BackupDB,
		PGRestoreDB:    cfg.Postgres.RestoreDB,
		FBBin:          cfg.Firebird.Bin,
		FBDataDir:      cfg.Firebird.DataDir,
		FBUser:         cfg.Firebird.User,
		FBPassword:     cfg.Firebird.Password,
		FBDatabase:     cfg.Firebird.Database,
		OpenSSL:        cfg.OpenSSL,
		PriorizaExeDir: cfg.PriorizaExeDir,
		SQLBackupDir:   cfg.SQLBackupDir,
		MonitorService: cfg.MonitorService,
		Integrators:    strings.Join(cfg.Integrators, ", "),
		LogsDir:        cfg.LogsDir,
	}
}

func parseIntegrators(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func (v configFormValues) applyTo(cfg config.Config) (config.Config, error) {
	port, err := strconv.Atoi(strings.TrimSpace(v.PGPort))
	if err != nil || port <= 0 || port > 65535 {
		return cfg, fmt.Errorf("porta inválida")
	}

	cfg.Postgres.Bin = winops.CleanPath(v.PGBin)
	cfg.Postgres.Data = winops.CleanPath(v.PGData)
	cfg.Postgres.Service = strings.TrimSpace(v.PGService)
	cfg.Postgres.Host = strings.TrimSpace(v.PGHost)
	cfg.Postgres.Port = port
	cfg.Postgres.User = strings.TrimSpace(v.PGUser)
	cfg.Postgres.Password = v.PGPassword
	cfg.Postgres.BackupDB = strings.TrimSpace(v.PGBackupDB)
	cfg.Postgres.RestoreDB = strings.TrimSpace(v.PGRestoreDB)
	cfg.Firebird.Bin = winops.CleanPath(v.FBBin)
	cfg.Firebird.DataDir = winops.CleanPath(v.FBDataDir)
	cfg.Firebird.User = strings.TrimSpace(v.FBUser)
	cfg.Firebird.Password = v.FBPassword
	cfg.Firebird.Database = strings.TrimSpace(winops.StripQuotes(v.FBDatabase))
	cfg.OpenSSL = winops.CleanPath(v.OpenSSL)
	cfg.PriorizaExeDir = winops.CleanPath(v.PriorizaExeDir)
	cfg.SQLBackupDir = winops.CleanPath(v.SQLBackupDir)
	cfg.MonitorService = strings.TrimSpace(v.MonitorService)
	cfg.Integrators = parseIntegrators(v.Integrators)
	cfg.LogsDir = strings.TrimSpace(winops.StripQuotes(v.LogsDir))
	if cfg.LogsDir == "" {
		cfg.LogsDir = config.DefaultLogsDir
	}
	return cfg, nil
}

func (m *Model) validateLogsDirInput(s string) error {
	dataDir := ""
	if m != nil {
		dataDir = strings.TrimSpace(m.dataDir)
	}
	if dataDir == "" {
		dir, err := config.UserDataDir()
		if err != nil {
			return err
		}
		dataDir = dir
	}
	return config.ValidateLogsDir(s, dataDir)
}

func (m *Model) openConfigForm() (tea.Model, tea.Cmd) {
	cfg := config.Default()
	if m.cfg != nil {
		cfg = *m.cfg
	}
	m.configDraft = configFormValuesFrom(cfg)
	m.configErr = ""
	m.configSaved = false
	m.pending = MenuItem{ID: ItemConfigEdit, Label: "Editar configuração"}
	m.form = m.buildConfigForm()
	m.screen = screenConfig
	return m, m.form.Init()
}

func (m *Model) buildConfigForm() *huh.Form {
	width := min(m.width-8, 72)
	return huh.NewForm(
		huh.NewGroup(
			huh.NewNote().
				Title("PostgreSQL").
				Description("Edite os parâmetros do PostgreSQL 17. A senha não é exibida."),
			huh.NewInput().Title("Pasta bin").Value(&m.configDraft.PGBin).Validate(requiredPath),
			huh.NewInput().Title("Pasta data").Value(&m.configDraft.PGData).Validate(requiredPath),
			huh.NewInput().Title("Serviço").Value(&m.configDraft.PGService).Validate(requiredText),
			huh.NewInput().Title("Host").Value(&m.configDraft.PGHost).Validate(requiredText),
			huh.NewInput().Title("Porta").Value(&m.configDraft.PGPort).Validate(requiredPort),
			huh.NewInput().Title("Usuário").Value(&m.configDraft.PGUser).Validate(requiredText),
			huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.configDraft.PGPassword),
			huh.NewInput().Title("Banco de backup").Value(&m.configDraft.PGBackupDB).Validate(requiredText),
			huh.NewInput().Title("Banco de restore").Value(&m.configDraft.PGRestoreDB).Validate(requiredText),
		),
		huh.NewGroup(
			huh.NewNote().
				Title("Firebird").
				Description("Edite os parâmetros do Firebird. A senha não é exibida."),
			huh.NewInput().Title("Pasta bin").Value(&m.configDraft.FBBin).Validate(requiredPath),
			huh.NewInput().Title("Pasta de dados").Value(&m.configDraft.FBDataDir).Validate(requiredPath),
			huh.NewInput().Title("Usuário").Value(&m.configDraft.FBUser).Validate(requiredText),
			huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.configDraft.FBPassword),
			huh.NewInput().Title("Banco").Value(&m.configDraft.FBDatabase).Validate(requiredText),
		),
		huh.NewGroup(
			huh.NewNote().
				Title("Caminhos e logs").
				Description("Integradores: separe vários serviços por vírgula. Pasta de logs: caminho relativo fica na pasta PriorizaOps; caminho absoluto é usado como está."),
			huh.NewInput().Title("OpenSSL").Value(&m.configDraft.OpenSSL).Validate(requiredPath),
			huh.NewInput().Title("Pasta dos executáveis Prioriza").Value(&m.configDraft.PriorizaExeDir).Validate(requiredPath),
			huh.NewInput().Title("Pasta de backup SQL").Value(&m.configDraft.SQLBackupDir).Validate(requiredPath),
			huh.NewInput().Title("Serviço do monitor").Value(&m.configDraft.MonitorService).Validate(requiredText),
			huh.NewInput().Title("Integradores").Description("Separe vários serviços por vírgula.").Value(&m.configDraft.Integrators),
			huh.NewInput().Title("Pasta de logs").Description("Relativo: dentro da pasta PriorizaOps. Absoluto: usado como está.").Value(&m.configDraft.LogsDir).Validate(m.validateLogsDirInput),
		),
		huh.NewGroup(
			huh.NewConfirm().
				Title("Salvar configuração?").
				Description("A configuração será gravada na pasta de dados do usuário.").
				Affirmative("Salvar").
				Negative("Cancelar").
				Value(&m.configDraft.ConfirmSave),
		),
	).
		WithTheme(huh.ThemeCharm()).
		WithShowHelp(true).
		WithWidth(width)
}

func (m *Model) updateConfigForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.String() == "esc" {
		m.closeConfigForm()
		return m, nil
	}
	if m.form == nil {
		m.closeConfigForm()
		return m, nil
	}

	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		if !m.configDraft.ConfirmSave {
			m.closeConfigForm()
			return m, nil
		}
		if err := m.saveEditedConfig(); err != nil {
			m.configErr = err.Error()
			m.form = m.buildConfigForm()
			return m, m.form.Init()
		}
		m.closeConfigForm()
		m.configSaved = true
		return m, nil
	case huh.StateAborted:
		m.closeConfigForm()
		return m, nil
	}
	return m, cmd
}

func (m *Model) saveEditedConfig() error {
	current := config.Default()
	if m.cfg != nil {
		current = *m.cfg
	}
	next, err := m.configDraft.applyTo(current)
	if err != nil {
		return err
	}

	dataDir := strings.TrimSpace(m.dataDir)
	if dataDir == "" {
		dir, dirErr := config.UserDataDir()
		if dirErr != nil {
			return dirErr
		}
		dataDir = dir
		m.dataDir = dir
	}
	if err := config.ValidateLogsDir(next.LogsDir, dataDir); err != nil {
		return err
	}
	if err := config.Save(dataDir, next); err != nil {
		return err
	}

	copied := next
	m.cfg = &copied
	m.logsPath = next.LogsPath(dataDir)
	if err := os.MkdirAll(m.logsPath, 0o755); err != nil {
		return fmt.Errorf("criar pasta de logs: %w", err)
	}
	return nil
}

func (m *Model) closeConfigForm() {
	m.form = nil
	m.configErr = ""
	m.screen = screenMenu
}

func (m *Model) configFormView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Editar configuração"))
	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Altere os parâmetros e confirme para salvar. Senhas não são exibidas."))
	b.WriteString("\n\n")
	if m.form != nil {
		b.WriteString(m.form.View())
	}
	if m.configErr != "" {
		b.WriteString("\n")
		b.WriteString(errorStyle.Render(m.configErr))
	}
	b.WriteString("\n")
	b.WriteString(footerStyle.Render("Enter confirma   Esc cancela"))
	return boxStyle.Width(max(m.width-4, 36)).Render(b.String())
}
