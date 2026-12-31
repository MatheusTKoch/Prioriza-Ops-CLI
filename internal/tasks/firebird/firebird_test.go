package firebird

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestRepairOrderFullMendBackup(t *testing.T) {
	cfg, db := fakeRepairEnv(t)
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	err := Repair(context.Background(), cfg, RepairInput{
		Auth: authFromConfig(cfg), Database: db, ConfirmName: "loja_.FDB",
	}, RepairDeps{Cmd: cmd}, rep)
	if err != nil {
		t.Fatalf("Repair: %v", err)
	}
	calls := cmd.Snapshot()
	if len(calls) != 3 {
		t.Fatalf("calls = %d, want 3: %#v", len(calls), calls)
	}
	if toolBase(calls[0].Name) != "gfix" || !containsArg(calls[0].Args, "-full") {
		t.Fatalf("first call should be gfix -full: %#v", calls[0])
	}
	if toolBase(calls[1].Name) != "gfix" || !containsArg(calls[1].Args, "-mend") {
		t.Fatalf("second call should be gfix -mend: %#v", calls[1])
	}
	if toolBase(calls[2].Name) != "gbak" || !containsArg(calls[2].Args, "-b") {
		t.Fatalf("third call should be gbak backup: %#v", calls[2])
	}
	out := filepath.Join(filepath.Dir(db), "BANCO_AJUSTADO.FBK")
	if calls[2].Args[len(calls[2].Args)-1] != out {
		t.Fatalf("backup output = %q, want %q", calls[2].Args[len(calls[2].Args)-1], out)
	}
}

func TestRepairDoesNotMendWithoutConfirmation(t *testing.T) {
	cfg, db := fakeRepairEnv(t)
	cmd := &winops.FakeCommander{}
	err := Repair(context.Background(), cfg, RepairInput{
		Auth: authFromConfig(cfg), Database: db, ConfirmName: "",
	}, RepairDeps{Cmd: cmd}, &job.RecordingReporter{})
	if err == nil {
		t.Fatal("expected repair to refuse mend without confirmation")
	}
	for _, call := range cmd.Snapshot() {
		if containsArg(call.Args, "-mend") {
			t.Fatalf("gfix -mend ran without confirmation: %#v", call)
		}
		if toolBase(call.Name) == "gbak" {
			t.Fatalf("gbak ran without confirmation: %#v", call)
		}
	}
}

func TestSanitizeSQLFilesAndCommandOrder(t *testing.T) {
	cfg, dataDir := fakeSanitizeEnv(t)
	cmd := &winops.FakeCommander{}
	err := Sanitize(context.Background(), cfg, SanitizeInput{
		Auth: authFromConfig(cfg), DataDir: dataDir, DBName: "loja_", ConfirmName: "loja_",
	}, SanitizeDeps{Cmd: cmd}, &job.RecordingReporter{})
	if err != nil {
		t.Fatalf("Sanitize: %v", err)
	}

	antes, err := os.ReadFile(filepath.Join(dataDir, "comando_antes.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if string(antes) != ComandoAntesSQL {
		t.Fatalf("comando_antes.sql =\n%s", antes)
	}
	depois, err := os.ReadFile(filepath.Join(dataDir, "comando_depois.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if string(depois) != ComandoDepoisSQL {
		t.Fatalf("comando_depois.sql =\n%s", depois)
	}
	if !strings.Contains(string(depois), "WHERE EMPRESA_ID;") {
		t.Fatal("comando_depois.sql must keep the original incomplete WHERE EMPRESA_ID")
	}

	calls := cmd.Snapshot()
	want := []string{"isql", "gbak", "gbak", "isql", "gbak"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %d, want %d: %#v", len(calls), len(want), calls)
	}
	for i, tool := range want {
		if toolBase(calls[i].Name) != tool {
			t.Fatalf("call %d = %s, want %s", i, calls[i].Name, tool)
		}
	}
	if !containsArg(calls[1].Args, "-l") {
		t.Fatalf("first backup should use -l: %#v", calls[1].Args)
	}
	if !containsArg(calls[2].Args, "-r") || !containsArg(calls[2].Args, "o") {
		t.Fatalf("restore should use -r o: %#v", calls[2].Args)
	}
	if !argHasSuffix(calls[0].Args, "loja_.FDB") {
		t.Fatalf("antes isql db = %#v", calls[0].Args)
	}
	if !argHasSuffix(calls[3].Args, "loja__NOVO.FDB") {
		t.Fatalf("depois isql db = %#v", calls[3].Args)
	}
}

func TestSanitizeRefusesWithoutConfirmation(t *testing.T) {
	cfg, dataDir := fakeSanitizeEnv(t)
	cmd := &winops.FakeCommander{}
	err := Sanitize(context.Background(), cfg, SanitizeInput{
		Auth: authFromConfig(cfg), DataDir: dataDir, DBName: "loja_", ConfirmName: "outro",
	}, SanitizeDeps{Cmd: cmd}, &job.RecordingReporter{})
	if err == nil {
		t.Fatal("expected sanitize to refuse mismatched confirmation")
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("sanitize must not run commands without confirmation: %#v", cmd.Snapshot())
	}
}

func TestFirebirdLogsOmitPasswords(t *testing.T) {
	cfg, db := fakeRepairEnv(t)
	secret := "fb-secret"
	auth := authFromConfig(cfg)
	auth.Password = secret
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		return winops.Result{Stdout: "using password " + secret}, nil
	}}
	rep := &job.RecordingReporter{}
	if err := Repair(context.Background(), cfg, RepairInput{
		Auth: auth, Database: db, ConfirmName: "loja_.FDB",
	}, RepairDeps{Cmd: cmd}, rep); err != nil {
		t.Fatal(err)
	}
	for _, line := range rep.Logs {
		if strings.Contains(line, secret) {
			t.Fatalf("log leaked password: %s", line)
		}
	}
	for _, call := range cmd.Snapshot() {
		logged := winops.FormatCmd(call.Name, call.Args)
		if strings.Contains(logged, secret) {
			t.Fatalf("formatted command leaked password: %s", logged)
		}
	}
}

func fakeRepairEnv(t *testing.T) (config.Config, string) {
	t.Helper()
	bin := fakeFBBin(t, "gfix", "gbak")
	data := t.TempDir()
	db := filepath.Join(data, "loja_.FDB")
	if err := os.WriteFile(db, []byte("fdb"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Firebird.Bin = bin
	cfg.Firebird.DataDir = data
	return cfg, db
}

func fakeSanitizeEnv(t *testing.T) (config.Config, string) {
	t.Helper()
	bin := fakeFBBin(t, "isql", "gbak")
	data := t.TempDir()
	if err := os.WriteFile(filepath.Join(data, "loja_.FDB"), []byte("fdb"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.Firebird.Bin = bin
	cfg.Firebird.DataDir = data
	return cfg, data
}

func fakeFBBin(t *testing.T, tools ...string) string {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range tools {
		if err := os.WriteFile(filepath.Join(bin, tool+".exe"), []byte("fake"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func toolBase(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(strings.ToLower(base), ".exe")
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

func argHasSuffix(args []string, suffix string) bool {
	for _, arg := range args {
		if strings.HasSuffix(arg, suffix) {
			return true
		}
	}
	return false
}
