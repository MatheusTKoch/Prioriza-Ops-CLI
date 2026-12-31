package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"

	"prioriza-ops-cli/internal/tasks/firebird"
	"prioriza-ops-cli/internal/winops"
)

const (
	promptCertMenu = "cert-menu"
	promptPFX      = "pfx"
	promptCSR      = "csr"
	promptMonitor  = "monitor"
	promptSicoob   = "sicoob"
	promptCleanup  = "cleanup"
)

func (m *Model) openPrompt(kind string) {
	m.promptKind = kind
	m.promptErr = ""
	m.screen = screenPrompt
	m.form = m.buildPromptForm(kind)
}

func (m *Model) buildPromptForm(kind string) *huh.Form {
	width := min(m.width-8, 60)
	switch kind {
	case promptCertMenu:
		m.inputs.CertAction = "pfx"
		return huh.NewForm(
			huh.NewGroup(
				huh.NewSelect[string]().
					Title("Gerar PFX / CSR TXT").
					Description("Escolha a operação de certificado.").
					Options(
						huh.NewOption("Converter PFX legado", "pfx"),
						huh.NewOption("Gerar CSR Banrisul", "csr"),
					).
					Value(&m.inputs.CertAction),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case promptPFX:
		if m.inputs.OriginalName == "" {
			m.inputs.OriginalName = "original.pfx"
		}
		if m.inputs.OutputName == "" {
			m.inputs.OutputName = "certificado_compativel.pfx"
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Pasta do certificado").Value(&m.inputs.CertDir).Validate(requiredPath),
				huh.NewInput().Title("Arquivo original").Value(&m.inputs.OriginalName).Validate(requiredText),
				huh.NewInput().Title("Arquivo de saída").Value(&m.inputs.OutputName).Validate(requiredText),
				huh.NewInput().Title("Senha atual do PFX").EchoMode(huh.EchoModePassword).Value(&m.inputs.Password).Validate(requiredText),
				huh.NewInput().Title("Nova senha do PFX").EchoMode(huh.EchoModePassword).Value(&m.inputs.NewPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case promptCSR:
		if m.inputs.KeyPath == "" {
			m.inputs.KeyPath = "PrivKey_ApiPix_Desenv_Banrisul.pem"
		}
		if m.inputs.OpenSSLPath == "" && m.cfg != nil {
			m.inputs.OpenSSLPath = m.cfg.OpenSSL
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("CNPJ").Value(&m.inputs.CNPJ).Validate(requiredText),
				huh.NewInput().Title("OpenSSL (pasta ou openssl.exe)").Value(&m.inputs.OpenSSLPath),
				huh.NewInput().Title("Caminho da chave privada").Value(&m.inputs.KeyPath).Validate(requiredText),
				huh.NewInput().Title("Arquivo CSR de saída").Value(&m.inputs.CSROut),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case promptMonitor:
		if m.inputs.MonitorDir == "" && m.cfg != nil {
			m.inputs.MonitorDir = m.cfg.PriorizaExeDir
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Pasta do instalador do monitor").
					Description("Enter usa o padrão. Aspas são removidas. A pasta precisa existir.").
					Value(&m.inputs.MonitorDir).
					Validate(func(s string) error {
						folder := winops.StripQuotes(s)
						if folder == "" && m.cfg != nil {
							folder = m.cfg.PriorizaExeDir
						}
						if folder == "" {
							return fmt.Errorf("informe a pasta do instalador")
						}
						info, err := os.Stat(folder)
						if err != nil || !info.IsDir() {
							return fmt.Errorf("a pasta %s não existe", folder)
						}
						return nil
					}),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case promptSicoob:
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Caminho do arquivo PFX").Value(&m.inputs.PFXPath).Validate(requiredPath),
				huh.NewInput().Title("Pasta de saída").Value(&m.inputs.OutputDir).Validate(func(s string) error {
					dir := winops.StripQuotes(s)
					if dir == "" {
						return fmt.Errorf("informe a pasta de saída")
					}
					info, err := os.Stat(dir)
					if err != nil || !info.IsDir() {
						return fmt.Errorf("a pasta %s não existe", dir)
					}
					return nil
				}),
				huh.NewInput().Title("Senha do certificado").EchoMode(huh.EchoModePassword).Value(&m.inputs.Password).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case "pg-backup-dump":
		m.fillPGDefaults()
		if m.inputs.DBName == "" && m.cfg != nil {
			m.inputs.DBName = m.cfg.Postgres.BackupDB
		}
		if m.inputs.DestDir == "" {
			m.inputs.DestDir = m.exeDir
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Nome do banco").Value(&m.inputs.DBName).Validate(requiredText),
				huh.NewInput().Title("Pasta de destino do dump").Description("Padrão: pasta do executável.").Value(&m.inputs.DestDir).Validate(requiredPath),
				huh.NewInput().Title("Host").Value(&m.inputs.PGHost).Validate(requiredText),
				huh.NewInput().Title("Porta").Value(&m.inputs.PGPort).Validate(requiredPort),
				huh.NewInput().Title("Usuário").Value(&m.inputs.PGUser).Validate(requiredText),
				huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.inputs.PGPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case "pg-backup-sql":
		m.fillPGDefaults()
		if m.inputs.DBName == "" && m.cfg != nil {
			m.inputs.DBName = m.cfg.Postgres.BackupDB
		}
		if m.inputs.SQLBackupDir == "" && m.cfg != nil {
			m.inputs.SQLBackupDir = m.cfg.SQLBackupDir
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Nome do banco").Description("Padrão: prioriza.").Value(&m.inputs.DBName).Validate(requiredText),
				huh.NewInput().Title("Pasta de backup SQL").Description("A pasta precisa existir.").Value(&m.inputs.SQLBackupDir).Validate(requiredPath),
				huh.NewInput().Title("Host").Value(&m.inputs.PGHost).Validate(requiredText),
				huh.NewInput().Title("Porta").Value(&m.inputs.PGPort).Validate(requiredPort),
				huh.NewInput().Title("Usuário").Value(&m.inputs.PGUser).Validate(requiredText),
				huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.inputs.PGPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case "pg-restore":
		m.fillPGDefaults()
		if m.inputs.DBName == "" && m.cfg != nil {
			m.inputs.DBName = m.cfg.Postgres.RestoreDB
		}
		if m.inputs.DumpPath == "" && m.exeDir != "" {
			m.inputs.DumpPath = filepath.Join(m.exeDir, "backup.dump")
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Arquivo dump").Description("Padrão: backup.dump na pasta do executável.").Value(&m.inputs.DumpPath).Validate(requiredPath),
				huh.NewInput().Title("Banco de destino").Description("Padrão: correcao. A restauração apaga este banco.").Value(&m.inputs.DBName).Validate(requiredText),
				huh.NewInput().Title("Host").Value(&m.inputs.PGHost).Validate(requiredText),
				huh.NewInput().Title("Porta").Value(&m.inputs.PGPort).Validate(requiredPort),
				huh.NewInput().Title("Usuário").Value(&m.inputs.PGUser).Validate(requiredText),
				huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.inputs.PGPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case "fb-repair":
		m.fillFBDefaults()
		if m.inputs.FBDatabase == "" && m.cfg != nil {
			m.inputs.FBDatabase = firebird.DefaultDatabasePath(*m.cfg)
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Arquivo do banco Firebird").Value(&m.inputs.FBDatabase).Validate(requiredPath),
				huh.NewInput().Title("Usuário").Value(&m.inputs.FBUser).Validate(requiredText),
				huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.inputs.FBPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case "fb-sanitize":
		m.fillFBDefaults()
		if m.inputs.DBName == "" && m.cfg != nil {
			m.inputs.DBName = firebird.DefaultSanitizeName(*m.cfg)
		}
		if m.inputs.FBDataDir == "" && m.cfg != nil {
			m.inputs.FBDataDir = m.cfg.Firebird.DataDir
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().Title("Nome do banco de dados").Description("Sem a extensão .FDB. Padrão: loja_.").Value(&m.inputs.DBName).Validate(requiredText),
				huh.NewInput().Title("Pasta de dados").Value(&m.inputs.FBDataDir).Validate(requiredPath),
				huh.NewInput().Title("Usuário").Value(&m.inputs.FBUser).Validate(requiredText),
				huh.NewInput().Title("Senha").EchoMode(huh.EchoModePassword).Value(&m.inputs.FBPassword).Validate(requiredText),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	case promptCleanup:
		if m.inputs.PriorizaExeDir == "" && m.cfg != nil {
			m.inputs.PriorizaExeDir = m.cfg.PriorizaExeDir
		}
		return huh.NewForm(
			huh.NewGroup(
				huh.NewInput().
					Title("Pasta dos executáveis Prioriza").
					Description("Enter usa o padrão. Apenas .exe iniciando com número e CompanyName da Prioriza vão para a Lixeira. A pasta precisa existir.").
					Value(&m.inputs.PriorizaExeDir).
					Validate(func(s string) error {
						folder := winops.StripQuotes(s)
						if folder == "" && m.cfg != nil {
							folder = m.cfg.PriorizaExeDir
						}
						if folder == "" {
							return fmt.Errorf("informe a pasta dos executáveis Prioriza")
						}
						info, err := os.Stat(folder)
						if err != nil || !info.IsDir() {
							return fmt.Errorf("a pasta %s não existe", folder)
						}
						return nil
					}),
			),
		).WithTheme(huh.ThemeCharm()).WithShowHelp(true).WithWidth(width)
	default:
		return nil
	}
}

func (m *Model) fillPGDefaults() {
	if m.cfg == nil {
		return
	}
	if m.inputs.PGHost == "" {
		m.inputs.PGHost = m.cfg.Postgres.Host
	}
	if m.inputs.PGPort == "" {
		m.inputs.PGPort = strconv.Itoa(m.cfg.Postgres.Port)
	}
	if m.inputs.PGUser == "" {
		m.inputs.PGUser = m.cfg.Postgres.User
	}
	if m.inputs.PGPassword == "" {
		m.inputs.PGPassword = m.cfg.Postgres.Password
	}
}

func (m *Model) fillFBDefaults() {
	if m.cfg == nil {
		return
	}
	if m.inputs.FBUser == "" {
		m.inputs.FBUser = m.cfg.Firebird.User
	}
	if m.inputs.FBPassword == "" {
		m.inputs.FBPassword = m.cfg.Firebird.Password
	}
}

func requiredPort(s string) error {
	port, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || port <= 0 {
		return fmt.Errorf("porta inválida")
	}
	return nil
}

func requiredText(s string) error {
	if strings.TrimSpace(s) == "" {
		return fmt.Errorf("campo obrigatório")
	}
	return nil
}

func requiredPath(s string) error {
	if strings.TrimSpace(winops.StripQuotes(s)) == "" {
		return fmt.Errorf("campo obrigatório")
	}
	return nil
}

func (m *Model) finishPrompt() error {
	switch m.promptKind {
	case promptCertMenu:
		if m.inputs.CertAction == "csr" {
			m.openPrompt(promptCSR)
			return errPromptContinue
		}
		m.openPrompt(promptPFX)
		return errPromptContinue
	case promptPFX:
		m.inputs.CertDir = winops.StripQuotes(m.inputs.CertDir)
		m.inputs.OriginalName = winops.StripQuotes(m.inputs.OriginalName)
		m.inputs.OutputName = winops.StripQuotes(m.inputs.OutputName)
	case promptCSR:
		m.inputs.CNPJ = winops.StripQuotes(m.inputs.CNPJ)
		m.inputs.OpenSSLPath = winops.StripQuotes(m.inputs.OpenSSLPath)
		m.inputs.KeyPath = winops.StripQuotes(m.inputs.KeyPath)
		m.inputs.CSROut = winops.StripQuotes(m.inputs.CSROut)
		if m.inputs.CSROut == "" {
			m.inputs.CSROut = "CSR_ApiPix_Desenv_" + m.inputs.CNPJ + ".txt"
		}
	case promptMonitor:
		m.inputs.MonitorDir = winops.StripQuotes(m.inputs.MonitorDir)
		if m.inputs.MonitorDir == "" && m.cfg != nil {
			m.inputs.MonitorDir = m.cfg.PriorizaExeDir
		}
	case promptSicoob:
		m.inputs.PFXPath = winops.StripQuotes(m.inputs.PFXPath)
		m.inputs.OutputDir = winops.StripQuotes(m.inputs.OutputDir)
	case "pg-backup-dump":
		m.inputs.DBName = strings.TrimSpace(winops.StripQuotes(m.inputs.DBName))
		m.inputs.DestDir = winops.StripQuotes(m.inputs.DestDir)
		if m.inputs.DestDir == "" {
			m.inputs.DestDir = m.exeDir
		}
		m.inputs.PGHost = strings.TrimSpace(m.inputs.PGHost)
		m.inputs.PGUser = strings.TrimSpace(m.inputs.PGUser)
	case "pg-backup-sql":
		m.inputs.DBName = strings.TrimSpace(winops.StripQuotes(m.inputs.DBName))
		m.inputs.SQLBackupDir = winops.StripQuotes(m.inputs.SQLBackupDir)
		m.inputs.PGHost = strings.TrimSpace(m.inputs.PGHost)
		m.inputs.PGUser = strings.TrimSpace(m.inputs.PGUser)
	case "pg-restore":
		m.inputs.DumpPath = winops.StripQuotes(m.inputs.DumpPath)
		if m.inputs.DumpPath == "" && m.exeDir != "" {
			m.inputs.DumpPath = filepath.Join(m.exeDir, "backup.dump")
		}
		m.inputs.DBName = strings.TrimSpace(winops.StripQuotes(m.inputs.DBName))
		m.inputs.PGHost = strings.TrimSpace(m.inputs.PGHost)
		m.inputs.PGUser = strings.TrimSpace(m.inputs.PGUser)
	case "fb-repair":
		m.inputs.FBDatabase = winops.StripQuotes(m.inputs.FBDatabase)
		m.inputs.FBUser = strings.TrimSpace(m.inputs.FBUser)
	case "fb-sanitize":
		m.inputs.DBName = strings.TrimSpace(winops.StripQuotes(m.inputs.DBName))
		m.inputs.DBName = strings.TrimSuffix(m.inputs.DBName, ".FDB")
		m.inputs.DBName = strings.TrimSuffix(m.inputs.DBName, ".fdb")
		m.inputs.FBDataDir = winops.StripQuotes(m.inputs.FBDataDir)
		m.inputs.FBUser = strings.TrimSpace(m.inputs.FBUser)
	case promptCleanup:
		m.inputs.PriorizaExeDir = winops.StripQuotes(m.inputs.PriorizaExeDir)
		if m.inputs.PriorizaExeDir == "" && m.cfg != nil {
			m.inputs.PriorizaExeDir = m.cfg.PriorizaExeDir
		}
	}
	return nil
}

var errPromptContinue = fmt.Errorf("prompt continue")
