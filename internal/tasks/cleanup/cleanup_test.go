package cleanup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

type mapCompany map[string]string

func (m mapCompany) CompanyName(path string) (string, error) {
	name := filepath.Base(path)
	company, ok := m[name]
	if !ok {
		return "", nil
	}
	return company, nil
}

type fakeRecycler struct {
	paths []string
	fail  map[string]error
}

func (f *fakeRecycler) Recycle(path string) error {
	f.paths = append(f.paths, path)
	if err := f.fail[path]; err != nil {
		return err
	}
	return os.Remove(path)
}

func TestQueueHasFiveStepsInOrder(t *testing.T) {
	if len(Steps) != 5 {
		t.Fatalf("Steps = %d, want 5", len(Steps))
	}
	want := []string{
		"Arquivos Temporários do Usuário",
		"Arquivos Temporários do Windows",
		"Prefetch e cache de download do Windows Update",
		"Limpeza de Cache DNS",
		"Executáveis Antigos Prioriza",
	}
	for i, name := range want {
		if Steps[i] != name {
			t.Fatalf("Steps[%d] = %q, want %q", i, Steps[i], name)
		}
	}

	env := newCleanupEnv(t)
	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(rep.Begins) != 5 {
		t.Fatalf("begins = %#v", rep.Begins)
	}
	for i := 0; i < 5; i++ {
		if rep.Begins[i] != i {
			t.Fatalf("step order begins[%d] = %d", i, rep.Begins[i])
		}
		if rep.Completed[i].Index != i {
			t.Fatalf("complete[%d] = %+v", i, rep.Completed[i])
		}
	}
	if !strings.Contains(strings.Join(rep.Logs, "\n"), "[1/5]") || !strings.Contains(strings.Join(rep.Logs, "\n"), "[5/5]") {
		t.Fatalf("live log missing X/N markers:\n%s", strings.Join(rep.Logs, "\n"))
	}
}

func TestFileInUseContinuesAndCountsErrors(t *testing.T) {
	env := newCleanupEnv(t)
	okFile := filepath.Join(env.userTemp, "ok.tmp")
	busyFile := filepath.Join(env.userTemp, "busy.tmp")
	if err := os.WriteFile(okFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(busyFile, []byte("busy"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.deps.RemoveFile = func(path string) error {
		if filepath.Base(path) == "busy.tmp" {
			return errors.New("arquivo em uso")
		}
		return os.Remove(path)
	}

	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if winops.FileExists(okFile) {
		t.Fatal("arquivo livre deveria ter sido removido")
	}
	if !winops.FileExists(busyFile) {
		t.Fatal("arquivo em uso não deveria abortar nem sumir")
	}
	if len(rep.Begins) != 5 {
		t.Fatalf("a fila deve continuar após arquivo em uso, begins=%#v", rep.Begins)
	}
	if rep.Completed[0].Status != job.StatusOK {
		t.Fatalf("etapa de temps = %s, want OK", rep.Completed[0].Status)
	}
	logs := strings.Join(rep.Logs, "\n")
	if !strings.Contains(logs, "busy.tmp") || !strings.Contains(logs, "2 removidos, 1 em uso/erro") {
		t.Fatalf("log deveria contar removidos e erros:\n%s", logs)
	}
}

func TestExeFilterStartsWithDigitCompanyAndExtension(t *testing.T) {
	env := newCleanupEnv(t)
	dir := env.exeDir
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("1Prioriza.exe", "old")
	write("2Outra.exe", "other-company")
	write("Prioriza.exe", "no-digit")
	write("3NotExe.txt", "txt")
	write("4Prioriza.EXE", "upper")
	if err := os.Mkdir(filepath.Join(dir, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join("nested", "9Prioriza.exe"), "nested")

	env.deps.Company = mapCompany{
		"1Prioriza.exe": "Prioriza Solucoes Tecnologicas",
		"2Outra.exe":    "Outra Empresa",
		"Prioriza.exe":  "Prioriza Solucoes Tecnologicas",
		"4Prioriza.EXE": "prioriza solucoes tecnologicas ltda",
		"9Prioriza.exe": "Prioriza Solucoes Tecnologicas",
		"3NotExe.txt":   "Prioriza Solucoes Tecnologicas",
	}
	rec := &fakeRecycler{}
	env.deps.Recycle = rec

	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if winops.FileExists(filepath.Join(dir, "1Prioriza.exe")) {
		t.Fatal("1Prioriza.exe deveria ir para a Lixeira")
	}
	if winops.FileExists(filepath.Join(dir, "4Prioriza.EXE")) {
		t.Fatal("4Prioriza.EXE deveria ir para a Lixeira")
	}
	for _, keep := range []string{"2Outra.exe", "Prioriza.exe", "3NotExe.txt", filepath.Join("nested", "9Prioriza.exe")} {
		if !winops.FileExists(filepath.Join(dir, keep)) {
			t.Fatalf("%s deveria ser ignorado", keep)
		}
	}
	if len(rec.paths) != 2 {
		t.Fatalf("recycler paths = %#v, want 2 matching files", rec.paths)
	}

	if !MatchesOldPriorizaExe("1Prioriza.exe", CompanyTarget) {
		t.Fatal("digit + exe + company should match")
	}
	if MatchesOldPriorizaExe("Prioriza.exe", CompanyTarget) {
		t.Fatal("name without leading digit must be ignored")
	}
	if MatchesOldPriorizaExe("1Prioriza.dll", CompanyTarget) {
		t.Fatal("non-exe must be ignored")
	}
	if MatchesOldPriorizaExe("1Prioriza.exe", "Outra Empresa") {
		t.Fatal("company mismatch must be ignored")
	}
}

func TestPrefetchSkippedWhenNotAdmin(t *testing.T) {
	env := newCleanupEnv(t)
	prefFile := filepath.Join(env.prefetch, "CACHE.pf")
	wuFile := filepath.Join(env.updateCache, "update.bin")
	if err := os.WriteFile(prefFile, []byte("pf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wuFile, []byte("wu"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.deps.IsAdmin = func() bool { return false }

	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !winops.FileExists(prefFile) || !winops.FileExists(wuFile) {
		t.Fatal("sem Admin, Prefetch e SoftwareDistribution\\Download não devem ser limpos")
	}
	if len(rep.Completed) < 3 || rep.Completed[2].Status != job.StatusSkipped {
		t.Fatalf("prefetch step = %+v, want PULADO", rep.Completed)
	}
	if !strings.Contains(rep.Completed[2].Detail, "Administrador") {
		t.Fatalf("PULADO deve mencionar Administrador: %q", rep.Completed[2].Detail)
	}
	if !strings.Contains(rep.Completed[2].Detail, "inicialização") {
		t.Fatalf("PULADO deve dizer que o app solicita Administrador na inicialização: %q", rep.Completed[2].Detail)
	}
	if !strings.Contains(rep.Completed[2].Detail, "Prefetch") {
		t.Fatalf("PULADO deve dizer que Prefetch e o cache do Windows Update precisam da elevação: %q", rep.Completed[2].Detail)
	}
	if len(rep.Begins) != 5 {
		t.Fatalf("as outras etapas devem continuar, begins=%#v", rep.Begins)
	}
	if rep.Completed[0].Status != job.StatusOK || rep.Completed[4].Status != job.StatusOK {
		t.Fatalf("demais etapas: %+v", rep.Completed)
	}
}

func TestPrefetchCleanedWhenAdmin(t *testing.T) {
	env := newCleanupEnv(t)
	prefFile := filepath.Join(env.prefetch, "CACHE.pf")
	wuFile := filepath.Join(env.updateCache, "update.bin")
	if err := os.WriteFile(prefFile, []byte("pf"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wuFile, []byte("wu"), 0o644); err != nil {
		t.Fatal(err)
	}
	env.deps.IsAdmin = func() bool { return true }

	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if winops.FileExists(prefFile) || winops.FileExists(wuFile) {
		t.Fatal("com Admin, Prefetch e cache do Windows Update devem ser limpos")
	}
	if rep.Completed[2].Status != job.StatusOK {
		t.Fatalf("prefetch step = %s, want OK", rep.Completed[2].Status)
	}
}

func TestNoRecycleBinWipeOrSFCDismInCode(t *testing.T) {
	roots := []string{".", filepath.Join("..", "..", "..")}
	forbidden := []string{
		"Clear-RecycleBin",
		"SHEmptyRecycleBin",
		"EmptyRecycleBin",
		"empty recycle",
		"esvaziar a lixeira",
		"sfc /",
		"sfc.exe",
		"dism.exe",
		"DISM",
	}
	var hits []string
	for _, root := range roots {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			if strings.HasSuffix(path, "_test.go") {
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := string(data)
			lower := strings.ToLower(text)
			for _, token := range forbidden {
				if strings.Contains(text, token) || strings.Contains(lower, strings.ToLower(token)) {
					hits = append(hits, path+": "+token)
				}
			}
			return nil
		})
	}
	if len(hits) > 0 {
		t.Fatalf("código não deve esvaziar a Lixeira nem chamar sfc/DISM: %v", hits)
	}
}

func TestFlushDNSUsesIpconfig(t *testing.T) {
	env := newCleanupEnv(t)
	rep := &job.RecordingReporter{}
	if err := Run(context.Background(), env.input, env.deps, rep); err != nil {
		t.Fatalf("Run: %v", err)
	}
	found := false
	for _, call := range env.cmd.Snapshot() {
		if call.Name == "ipconfig" && len(call.Args) == 1 && call.Args[0] == "/flushdns" {
			found = true
		}
		joined := strings.ToLower(call.Name + " " + strings.Join(call.Args, " "))
		if strings.Contains(joined, "sfc") || strings.Contains(joined, "dism") {
			t.Fatalf("comando proibido: %+v", call)
		}
	}
	if !found {
		t.Fatalf("esperava ipconfig /flushdns, calls=%#v", env.cmd.Snapshot())
	}
}

type cleanupEnv struct {
	userTemp    string
	windowsTemp string
	prefetch    string
	updateCache string
	exeDir      string
	cmd         *winops.FakeCommander
	input       Input
	deps        Deps
}

func newCleanupEnv(t *testing.T) cleanupEnv {
	t.Helper()
	userTemp := t.TempDir()
	windowsTemp := t.TempDir()
	prefetch := t.TempDir()
	updateCache := t.TempDir()
	exeDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(userTemp, "user.tmp"), []byte("u"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(windowsTemp, "win.tmp"), []byte("w"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := &winops.FakeCommander{}
	return cleanupEnv{
		userTemp:    userTemp,
		windowsTemp: windowsTemp,
		prefetch:    prefetch,
		updateCache: updateCache,
		exeDir:      exeDir,
		cmd:         cmd,
		input:       Input{PriorizaExeDir: exeDir, DefaultExeDir: exeDir},
		deps: Deps{
			Cmd:         cmd,
			IsAdmin:     func() bool { return true },
			UserTemp:    userTemp,
			WindowsTemp: windowsTemp,
			Prefetch:    prefetch,
			UpdateCache: updateCache,
			Company:     mapCompany{},
			Recycle:     &fakeRecycler{},
		},
	}
}
