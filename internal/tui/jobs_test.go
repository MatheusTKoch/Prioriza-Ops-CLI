package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/runner"
	"prioriza-ops-cli/internal/winops"
)

func TestUtilitariosAdminFlagsRemain(t *testing.T) {
	want := map[string]bool{
		"pg-config":     true,
		"pg-firewall":   true,
		"certs-pfx-csr": false,
		"monitor":       true,
		"sicoob-boleto": false,
		"optimize-time": true,
	}
	for _, item := range Tabs()[TabUtilitarios].Items {
		admin, ok := want[item.ID]
		if !ok {
			t.Fatalf("unexpected util item %s", item.ID)
		}
		if item.RequiresAdmin != admin {
			t.Fatalf("%s RequiresAdmin = %v, want %v", item.ID, item.RequiresAdmin, admin)
		}
	}
}

func TestSelectingPGConfigIsBlockedWhenNotAdmin(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	cfg := config.Default()
	m := NewModel(&cfg)
	m.unlocked = true
	m.tabIndex = TabUtilitarios
	m.itemIndex = 0

	m.activate()
	if m.screen != screenBlocked {
		t.Fatalf("screen = %v, want blocked", m.screen)
	}
	if m.exec != nil {
		t.Fatal("Aplicar Config PG 17 must not start without Admin")
	}
}

func TestLimpezaJobIsNotStub(t *testing.T) {
	cfg := config.Default()
	item := Tabs()[TabLimpeza].Items[0]
	if item.RequiresAdmin {
		t.Fatal("limpeza rápida não deve exigir Admin para a fila inteira")
	}
	if !isCleanupItem(item) {
		t.Fatal("cleanup-quick should be a real cleanup job")
	}
	if isUtilitariosItem(item) || isBancosItem(item) {
		t.Fatal("cleanup-quick must not be classified as utilitários or bancos")
	}

	userTemp := t.TempDir()
	winTemp := t.TempDir()
	prefetch := t.TempDir()
	wuCache := t.TempDir()
	exeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(userTemp, "a.tmp"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	job := buildCleanupJob(item, cfg, RuntimeDeps{
		Cmd:             &winops.FakeCommander{},
		IsAdmin:         func() bool { return false },
		CleanupUserTemp: userTemp,
		CleanupWinTemp:  winTemp,
		CleanupPrefetch: prefetch,
		CleanupWUCache:  wuCache,
		CleanupCompany:  fakeCleanupCompany{},
		CleanupRecycle:  fakeCleanupRecycler{},
	}, jobInputs{PriorizaExeDir: exeDir}, t.TempDir())
	if len(job.Steps) != 5 {
		t.Fatalf("cleanup steps = %d, want 5", len(job.Steps))
	}
	progress := NewProgress(job.Title, job.Steps)
	if err := RunJob(context.Background(), job, progress); err != nil {
		t.Fatalf("cleanup job: %v", err)
	}
	if progress.Steps[2].Status != StatusSkipped {
		t.Fatalf("prefetch sem Admin = %s, want PULADO", progress.Steps[2].Status)
	}
	for i, step := range progress.Steps {
		if i == 2 {
			continue
		}
		if step.Status != StatusOK {
			t.Fatalf("cleanup step %d = %s, want OK", i, step.Status)
		}
		if strings.Contains(strings.Join(progress.Logs, "\n"), notImplementedDetail) {
			t.Fatal("cleanup job must not use StubJob")
		}
	}
}

func TestCleanupPromptOpensBeforeJob(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabLimpeza
	m.itemIndex = 0
	m.activate()
	if m.screen != screenPrompt {
		t.Fatalf("screen = %v, want prompt", m.screen)
	}
	if m.exec != nil {
		t.Fatal("limpeza rápida deve pedir a pasta dos executáveis antes de executar")
	}
}

type fakeCleanupCompany struct{}

func (fakeCleanupCompany) CompanyName(string) (string, error) { return "", nil }

type fakeCleanupRecycler struct{}

func (fakeCleanupRecycler) Recycle(string) error { return nil }

func TestBancosPromptOpensBeforeJob(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabBancos
	m.itemIndex = 0
	m.activate()
	if m.screen != screenPrompt {
		t.Fatalf("screen = %v, want prompt", m.screen)
	}
	if m.exec != nil {
		t.Fatal("bancos job must wait for the prompt")
	}
}

func TestRestoreConfirmRejectsWrongName(t *testing.T) {
	cfg := config.Default()
	m := NewModel(&cfg)
	m.pending = Tabs()[TabBancos].Items[2]
	m.inputs.DBName = "correcao"
	m.confirmTyped = "prioriza"
	m.screen = screenConfirm
	m.form = nil
	_, _ = m.updateConfirmName(nil)
	// Drive the confirmation helper directly.
	expected := bancosConfirmExpected(m.pending, m.inputs)
	if expected != "correcao" {
		t.Fatalf("expected confirm name %q", expected)
	}
	if strings.TrimSpace("prioriza") == expected {
		t.Fatal("wrong typed name must not match")
	}

	job := buildBancosJob(m.pending, cfg, RuntimeDeps{Cmd: &winops.FakeCommander{}}, jobInputs{
		DBName:      "correcao",
		DumpPath:    filepath.Join(t.TempDir(), "missing.dump"),
		ConfirmName: "prioriza",
		PGHost:      cfg.Postgres.Host,
		PGPort:      "5432",
		PGUser:      cfg.Postgres.User,
		PGPassword:  cfg.Postgres.Password,
	}, t.TempDir(), t.TempDir())
	progress := NewProgress(job.Title, job.Steps)
	if err := RunJob(context.Background(), job, progress); err == nil {
		t.Fatal("restore job must refuse a mismatched confirmation")
	}
}

func TestBancosJobsAreNotStubs(t *testing.T) {
	cfg := config.Default()
	for _, item := range Tabs()[TabBancos].Items {
		if !isBancosItem(item) {
			t.Fatalf("%s should be a real bancos job", item.ID)
		}
		job := buildBancosJob(item, cfg, RuntimeDeps{Cmd: &winops.FakeCommander{}}, jobInputs{}, t.TempDir(), t.TempDir())
		if len(job.Steps) < 2 {
			t.Fatalf("%s should expose real steps, got %#v", item.ID, job.Steps)
		}
	}
}

func TestBuildUtilJobUsesRealSteps(t *testing.T) {
	cfg := config.Default()
	item := Tabs()[TabUtilitarios].Items[1] // firewall
	job := buildUtilJob(item, cfg, RuntimeDeps{Cmd: &winops.FakeCommander{}}, jobInputs{}, t.TempDir())
	if len(job.Steps) != 2 {
		t.Fatalf("firewall steps = %d, want 2", len(job.Steps))
	}
	progress := NewProgress(job.Title, job.Steps)
	if err := RunJob(context.Background(), job, progress); err != nil {
		t.Fatalf("firewall job: %v", err)
	}
	for i, step := range progress.Steps {
		if step.Status != StatusOK {
			t.Fatalf("firewall step %d = %s", i, step.Status)
		}
	}
}

func TestExecLogOmitsPasswords(t *testing.T) {
	dir := t.TempDir()
	progress := NewProgress("pfx", []string{"a"})
	err := runLogged(dir, "certs-pfx", time.Date(2026, 12, 28, 21, 6, 0, 0, time.UTC), sliceReporter{progress: progress}, []string{"senha-secreta"}, func(jr jobReporter) error {
		jr.Log("usando senha senha-secreta")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.log"))
	if len(matches) != 1 {
		t.Fatalf("expected one log file, got %v", matches)
	}
	data, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "senha-secreta") {
		t.Fatalf("log leaked password:\n%s", data)
	}
}

func TestMonitorPromptOpensBeforeJob(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: true})

	cfg := config.Default()
	m := NewModel(&cfg)
	m.unlocked = true
	m.tabIndex = TabUtilitarios
	m.itemIndex = 3 // monitor
	m.activate()
	if m.screen != screenPrompt {
		t.Fatalf("screen = %v, want prompt", m.screen)
	}
	if m.exec != nil {
		t.Fatal("monitor job must wait for the folder prompt")
	}
}
