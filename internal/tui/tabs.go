package tui

import "prioriza-ops-cli/internal/tasks/windows"

// Tab is one of the sections available in the TUI.
type Tab struct {
	Title             string
	PasswordProtected bool
	Items             []MenuItem
}

// MenuItem is a selectable action. Execution of real operations comes later.
type MenuItem struct {
	ID            string
	Label         string
	RequiresAdmin bool
	Steps         []string
}

const (
	TabUtilitarios = 0
	TabBancos      = 1
	TabLimpeza     = 2
	TabSistema     = 3

	ItemSystemUpdate = "system-update"
	ItemConfigEdit   = "system-config"
)

// Tabs returns the visible tab list, including Sistema / Configuração.
func Tabs() []Tab {
	return []Tab{
		{
			Title:             "Utilitários Prioriza",
			PasswordProtected: true,
			Items: []MenuItem{
				{ID: "pg-config", Label: "Aplicar Config PG 17", RequiresAdmin: true, Steps: []string{
					"Detectar instalação do PostgreSQL 17",
					"Verificar monitor e integradores",
					"Aguardar encerramento dos serviços",
					"Parar serviço do PostgreSQL 17",
					"Backup datado de postgresql.conf e pg_hba.conf",
					"Gravar arquivos de configuração",
					"Iniciar PostgreSQL 17 e validar porta",
				}},
				{ID: "pg-firewall", Label: "Liberar PG no Firewall (Admin)", RequiresAdmin: true, Steps: []string{
					"Remover regra Postgre_entrada",
					"Adicionar regra de entrada TCP",
				}},
				{ID: "certs-pfx-csr", Label: "Gerar PFX / CSR TXT", Steps: []string{"Gerar PFX / CSR TXT"}},
				{ID: "monitor", Label: "Instalar Monitor (Admin)", RequiresAdmin: true, Steps: []string{
					"Remover serviço gen_monitor_apps",
					"Remover serviço prioriza_monitor_apps",
					"Instalar monitor_de_apps",
					"Iniciar serviço do monitor",
				}},
				{ID: "sicoob-boleto", Label: "Renovar Arquivos Boleto Sicoob", Steps: []string{
					"Gerar Certificado.pem",
					"Gerar Certificado.crt",
					"Gerar Certificado.key",
				}},
				{ID: "optimize-time", Label: "Otimizar e Atualizar Horário (Admin)", RequiresAdmin: true, Steps: []string{
					"Desabilitando Windows Update",
					"Desabilitando Telemetria e Diagnósticos",
					"Desabilitando SysMain (Superfetch)",
					"Desabilitando Indexação do Windows Search",
					"Desabilitando Otimização de Entrega (DoSvc)",
					"Limpando Arquivos Temporários",
					"Configurando servidores e sincronizando horário",
				}},
			},
		},
		{
			Title: "Bancos de Dados",
			Items: []MenuItem{
				{ID: "pg-backup-dump", Label: "PostgreSQL Backup .dump", Steps: []string{
					"Verificar se o banco existe",
					"Gerar backup .dump",
				}},
				{ID: "pg-backup-sql", Label: "PostgreSQL Backup .sql + .zip", Steps: []string{
					"Preparar pasta de backup",
					"Gerar BANCO.sql",
					"Compactar backup.zip",
					"Remover BANCO.sql",
				}},
				{ID: "pg-restore", Label: "PostgreSQL Restaurar .dump", Steps: []string{
					"Encerrar conexões ativas",
					"Recriar banco (drop + create)",
					"Restaurar estrutura (pre-data)",
					"Restaurar dados (data)",
					"Ajuste de dados legados (agenda/usuario)",
					"Limpar fornecedores órfãos",
					"Restaurar índices e constraints (post-data)",
				}},
				{ID: "fb-repair", Label: "Firebird Reparar e Backup", Steps: []string{
					"Validar banco com gfix -full",
					"Reparar com gfix -mend",
					"Backup BANCO_AJUSTADO.FBK",
				}},
				{ID: "fb-sanitize", Label: "Firebird Saneamento/Rede", Steps: []string{
					"Gravar comandos SQL",
					"Executar comandos antes do backup",
					"Backup do banco original",
					"Restore para banco novo",
					"Executar comandos depois do restore",
					"Backup do banco novo",
				}},
			},
		},
		{
			Title: "Limpeza e Performance PC",
			Items: []MenuItem{
				{
					ID:    "cleanup-quick",
					Label: "Executar limpeza rápida",
					Steps: []string{
						"Arquivos Temporários do Usuário",
						"Arquivos Temporários do Windows",
						"Prefetch e cache de download do Windows Update",
						"Limpeza de Cache DNS",
						"Executáveis Antigos Prioriza",
					},
				},
				{
					ID:            "disable-uac",
					Label:         "Desativar UAC (Admin)",
					RequiresAdmin: true,
					Steps:         append([]string(nil), windows.DisableUACSteps...),
				},
				{
					ID:            "adjust-power",
					Label:         "Ajustar Opções de Energia (Admin)",
					RequiresAdmin: true,
					Steps:         append([]string(nil), windows.AdjustPowerSteps...),
				},
			},
		},
		{
			Title: "Sistema / Configuração",
			Items: []MenuItem{
				{
					ID:    ItemConfigEdit,
					Label: "Editar configuração",
				},
				{
					ID:    ItemSystemUpdate,
					Label: "Verificar e Atualizar Agora",
					Steps: []string{
						"Verificar versão remota",
						"Baixar atualização",
						"Validar SHA-256",
						"Substituir executável",
						"Reabrir o aplicativo",
					},
				},
			},
		},
	}
}

// TabTitles returns the visible tab titles in order.
func TabTitles() []string {
	tabs := Tabs()
	titles := make([]string, len(tabs))
	for i, tab := range tabs {
		titles[i] = tab.Title
	}
	return titles
}
