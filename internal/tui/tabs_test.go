package tui

import (
	"testing"
)

func TestTabsIncludeSistemaConfiguracao(t *testing.T) {
	tabs := Tabs()
	if len(tabs) != 4 {
		t.Fatalf("got %d tabs, want 4", len(tabs))
	}

	want := []string{
		"Utilitários Prioriza",
		"Bancos de Dados",
		"Limpeza e Performance PC",
		"Sistema / Configuração",
	}
	for i, title := range want {
		if tabs[i].Title != title {
			t.Fatalf("tab %d title = %q, want %q", i, tabs[i].Title, title)
		}
	}

	if !tabs[TabUtilitarios].PasswordProtected {
		t.Fatal("Utilitários Prioriza must be password protected")
	}
	if tabs[TabSistema].PasswordProtected {
		t.Fatal("Sistema / Configuração must not be password protected")
	}
}

func TestMenuLabels(t *testing.T) {
	tabs := Tabs()

	wantUtil := []string{
		"Aplicar Config PG 17",
		"Liberar PG no Firewall (Admin)",
		"Gerar PFX / CSR TXT",
		"Instalar Monitor (Admin)",
		"Renovar Arquivos Boleto Sicoob",
		"Otimizar e Atualizar Horário (Admin)",
	}
	assertLabels(t, tabs[TabUtilitarios].Items, wantUtil)

	wantDB := []string{
		"PostgreSQL Backup .dump",
		"PostgreSQL Backup .sql + .zip",
		"PostgreSQL Restaurar .dump",
		"Firebird Reparar e Backup",
		"Firebird Saneamento/Rede",
	}
	assertLabels(t, tabs[TabBancos].Items, wantDB)

	wantClean := []string{
		"Executar limpeza rápida",
		"Desativar UAC (Admin)",
		"Ajustar Opções de Energia (Admin)",
	}
	assertLabels(t, tabs[TabLimpeza].Items, wantClean)

	wantSistema := []string{"Editar configuração", "Verificar e Atualizar Agora"}
	assertLabels(t, tabs[TabSistema].Items, wantSistema)
}

func assertLabels(t *testing.T, items []MenuItem, want []string) {
	t.Helper()
	if len(items) != len(want) {
		t.Fatalf("got %d items, want %d", len(items), len(want))
	}
	for i, label := range want {
		if items[i].Label != label {
			t.Fatalf("item %d = %q, want %q", i, items[i].Label, label)
		}
	}
}
