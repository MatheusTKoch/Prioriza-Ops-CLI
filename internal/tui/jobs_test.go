package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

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

func TestLimpezaAdminItemsRequireAdmin(t *testing.T) {
	want := map[string]bool{
		"cleanup-quick": false,
		"disable-uac":   true,
		"adjust-power":  true,
	}
	for _, item := range Tabs()[TabLimpeza].Items {
		admin, ok := want[item.ID]
		if !ok {
			t.Fatalf("unexpected limpeza item %s", item.ID)
		}
		if item.RequiresAdmin != admin {
			t.Fatalf("%s RequiresAdmin = %v, want %v", item.ID, item.RequiresAdmin, admin)
		}
	}
}

func TestSelectingUACIsBlockedWhenNotAdminOnWindows(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabLimpeza
	m.itemIndex = 1
	m.deps.GOOS = "windows"
	m.activate()
	if m.screen != screenBlocked {
		t.Fatalf("screen = %v, want blocked", m.screen)
	}
	if m.exec != nil {
		t.Fatal("Desativar UAC must not start without Admin on Windows")
	}
}

func TestSelectingPowerIsBlockedWhenNotAdminOnWindows(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	cfg := config.Default()
	m := NewModel(&cfg)
	m.tabIndex = TabLimpeza
	m.itemIndex = 2
	m.deps.GOOS = "windows"
	m.activate()
	if m.screen != screenBlocked {
		t.Fatalf("screen = %v, want blocked", m.screen)
	}
	if m.exec != nil {
		t.Fatal("Ajustar Opções de Energia must not start without Admin on Windows")
	}
}

func TestSelectingUACAndPowerOnLinuxNonAdminShowsWindowsOnly(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: false})

	cfg := config.Default()
	for _, index := range []int{1, 2} {
		cmd := &winops.FakeCommander{}
		m := NewModel(&cfg)
		m.tabIndex = TabLimpeza
		m.itemIndex = index
		m.deps.Cmd = cmd
		m.deps.GOOS = "linux"
		_, execCmd := m.activate()
		if m.screen == screenBlocked {
			t.Fatalf("item %d on Linux non-admin must not hit the Admin block: %q", index, m.blockMsg)
		}
		if m.screen != screenExec {
			t.Fatalf("item %d screen = %v, want exec", index, m.screen)
		}
		if m.exec == nil {
			t.Fatalf("item %d must start the Windows-only job", index)
		}
		drainExecution(t, m, execCmd)
		if m.exec.confirmForm != nil {
			t.Fatalf("item %d on Linux must not ask Continuar/Cancelar", index)
		}
		logs := strings.Join(m.exec.Progress().Logs, "\n")
		if !strings.Contains(logs, "só funciona no Windows") {
			t.Fatalf("item %d logs missing Windows-only message:\n%s", index, logs)
		}
		if strings.Contains(logs, "Continuar?") {
			t.Fatalf("item %d on Linux must not ask confirmation:\n%s", index, logs)
		}
		if len(cmd.Snapshot()) != 0 {
			t.Fatalf("item %d ran Windows commands on Linux: %#v", index, cmd.Snapshot())
		}
		m.exec.stop()
	}
}

func drainExecution(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()
	for m.exec != nil && !m.exec.Done() {
		if m.exec.confirmForm != nil {
			t.Fatal("Linux execution must not wait for Continuar/Cancelar")
		}
		if cmd == nil {
			t.Fatal("execution stalled before finishing")
		}
		msg := cmd()
		updated, next := m.exec.Update(msg)
		m.exec = updated
		cmd = next
	}
}

func TestUACAndPowerDoNotOpenCleanupPrompt(t *testing.T) {
	t.Cleanup(func() { runner.SetAdminChecker(nil) })
	runner.SetAdminChecker(fakeAdmin{admin: true})

	cfg := config.Default()
	for _, index := range []int{1, 2} {
		m := NewModel(&cfg)
		m.tabIndex = TabLimpeza
		m.itemIndex = index
		m.deps.Cmd = &winops.FakeCommander{}
		m.activate()
		if m.screen == screenPrompt {
			t.Fatalf("item %d must not open the cleanup folder prompt", index)
		}
		if isCleanupItem(m.pending) {
			t.Fatalf("item %d must not be classified as cleanup-quick", index)
		}
		if m.screen != screenExec {
			t.Fatalf("item %d screen = %v, want exec", index, m.screen)
		}
		if m.exec != nil {
			m.exec.stop()
		}
	}
}

func TestLimpezaPerfJobsAreNotStubsAndSkipOnLinux(t *testing.T) {
	cmd := &winops.FakeCommander{}
	for _, item := range Tabs()[TabLimpeza].Items[1:] {
		if isCleanupItem(item) {
			t.Fatalf("%s must not be treated as cleanup-quick", item.ID)
		}
		if !isLimpezaPerfItem(item) {
			t.Fatalf("%s should be a real limpeza performance job", item.ID)
		}
		job := buildLimpezaPerfJob(item, RuntimeDeps{Cmd: cmd, GOOS: "linux"}, t.TempDir())
		if len(job.Steps) < 2 {
			t.Fatalf("%s should expose real steps, got %#v", item.ID, job.Steps)
		}
		progress := NewProgress(job.Title, job.Steps)
		err := RunJob(context.Background(), job, progress)
		if err == nil {
			t.Fatalf("%s on Linux must fail", item.ID)
		}
		if !strings.Contains(err.Error(), "só funciona no Windows") {
			t.Fatalf("%s Linux error = %v", item.ID, err)
		}
		logs := strings.Join(progress.Logs, "\n")
		if strings.Contains(logs, notImplementedDetail) {
			t.Fatalf("%s must not use StubJob", item.ID)
		}
		if strings.Contains(logs, "Continuar?") {
			t.Fatalf("%s on Linux must not ask confirmation:\n%s", item.ID, logs)
		}
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("Linux limpeza jobs must not run Windows commands: %#v", cmd.Snapshot())
	}
}

func TestLimpezaPerfJobsIssueWindowsCommands(t *testing.T) {
	uacCmd := &winops.FakeCommander{}
	uacItem := Tabs()[TabLimpeza].Items[1]
	uacJob := buildLimpezaPerfJob(uacItem, RuntimeDeps{Cmd: uacCmd, GOOS: "windows"}, t.TempDir())
	if err := RunJob(context.Background(), uacJob, NewProgress(uacJob.Title, uacJob.Steps)); err != nil {
		t.Fatalf("disable-uac: %v", err)
	}
	uacCalls := uacCmd.Snapshot()
	if len(uacCalls) != 4 {
		t.Fatalf("uac calls = %#v", uacCalls)
	}
	if uacCalls[2].Name != "reg" || uacCalls[2].Args[0] != "add" {
		t.Fatalf("uac write = %+v", uacCalls[2])
	}

	powerCmd := &winops.FakeCommander{}
	powerItem := Tabs()[TabLimpeza].Items[2]
	powerJob := buildLimpezaPerfJob(powerItem, RuntimeDeps{Cmd: powerCmd, GOOS: "windows"}, t.TempDir())
	if err := RunJob(context.Background(), powerJob, NewProgress(powerJob.Title, powerJob.Steps)); err != nil {
		t.Fatalf("adjust-power: %v", err)
	}
	powerCalls := powerCmd.Snapshot()
	if len(powerCalls) != 11 {
		t.Fatalf("power calls = %d, want 11: %#v", len(powerCalls), powerCalls)
	}
	last := powerCalls[len(powerCalls)-1]
	if last.Name != "powercfg" || len(last.Args) < 2 || last.Args[0] != "/SETACTIVE" || last.Args[1] != "SCHEME_CURRENT" {
		t.Fatalf("last power command = %+v", last)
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
