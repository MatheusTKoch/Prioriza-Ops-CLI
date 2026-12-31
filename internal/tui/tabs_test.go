package tui

import (
	"strings"
	"testing"
)

func TestTabsExactlyThreeWithoutSistemaAtualizacao(t *testing.T) {
	tabs := Tabs()
	if len(tabs) != 3 {
		t.Fatalf("got %d tabs, want 3", len(tabs))
	}

	want := []string{
		"Utilitários Prioriza",
		"Bancos de Dados",
		"Limpeza e Performance PC",
	}
	for i, title := range want {
		if tabs[i].Title != title {
			t.Fatalf("tab %d title = %q, want %q", i, tabs[i].Title, title)
		}
	}

	for _, tab := range tabs {
		lower := strings.ToLower(tab.Title)
		if strings.Contains(lower, "sistema") || strings.Contains(lower, "atualização") || strings.Contains(lower, "atualizacao") {
			t.Fatalf("tab list must not include Sistema/Atualização, found %q", tab.Title)
		}
	}

	if !tabs[TabUtilitarios].PasswordProtected {
		t.Fatal("Utilitários Prioriza must be password protected")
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

	wantClean := []string{"Executar limpeza rápida"}
	assertLabels(t, tabs[TabLimpeza].Items, wantClean)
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
