package windows

import (
	"context"
	"errors"
	"strings"
	"testing"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestDisableUACReadsThenWritesNeverNotify(t *testing.T) {
	cmd := &winops.FakeCommander{Handler: func(name string, args []string, _ winops.Options) (winops.Result, error) {
		if name == "reg" && len(args) > 0 && args[0] == "query" {
			return winops.Result{Stdout: args[len(args)-1] + "    REG_DWORD    0x5"}, nil
		}
		return winops.Result{}, nil
	}}
	rep := &job.RecordingReporter{}
	err := DisableUAC(context.Background(), DisableUACDeps{Cmd: cmd, Confirm: rep, GOOS: "windows"}, rep)
	if err != nil {
		t.Fatalf("DisableUAC: %v", err)
	}
	if len(rep.Confirms) != 1 {
		t.Fatalf("confirms = %#v", rep.Confirms)
	}
	if !strings.Contains(rep.Confirms[0], "Nunca notificar") {
		t.Fatalf("confirm message: %q", rep.Confirms[0])
	}

	calls := cmd.Snapshot()
	if len(calls) != 4 {
		t.Fatalf("calls = %#v", calls)
	}
	assertCall(t, calls[0], "reg", "query", uacPolicyKey, "/v", "ConsentPromptBehaviorAdmin")
	assertCall(t, calls[1], "reg", "query", uacPolicyKey, "/v", "PromptOnSecureDesktop")
	assertCall(t, calls[2], "reg", "add", uacPolicyKey, "/v", "ConsentPromptBehaviorAdmin", "/t", "REG_DWORD", "/d", "0", "/f")
	assertCall(t, calls[3], "reg", "add", uacPolicyKey, "/v", "PromptOnSecureDesktop", "/t", "REG_DWORD", "/d", "0", "/f")

	joined := strings.Join(callLines(calls), "\n")
	if strings.Contains(joined, "EnableLUA") {
		t.Fatal("DisableUAC must not change EnableLUA")
	}
	logs := strings.Join(rep.Logs, "\n")
	if !strings.Contains(logs, "ConsentPromptBehaviorAdmin") || !strings.Contains(logs, "0x5") {
		t.Fatalf("current values should be logged:\n%s", logs)
	}
	if !strings.Contains(logs, "encerrar a sessão") {
		t.Fatalf("sign-out warning missing:\n%s", logs)
	}
	if len(rep.Completed) != 2 || rep.Completed[0].Status != job.StatusOK || rep.Completed[1].Status != job.StatusOK {
		t.Fatalf("completed = %#v", rep.Completed)
	}
}

func TestDisableUACCancelDoesNotWrite(t *testing.T) {
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{ConfirmFn: func(string) error {
		return errors.New("operação cancelada pelo usuário")
	}}
	err := DisableUAC(context.Background(), DisableUACDeps{Cmd: cmd, Confirm: rep, GOOS: "windows"}, rep)
	if err == nil {
		t.Fatal("cancel must stop DisableUAC")
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("cancel must not run commands: %#v", cmd.Snapshot())
	}
}

func TestDisableUACLinuxDoesNotRunWindowsCommands(t *testing.T) {
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	err := DisableUAC(context.Background(), DisableUACDeps{Cmd: cmd, Confirm: rep, GOOS: "linux"}, rep)
	if err == nil {
		t.Fatal("Linux must refuse DisableUAC")
	}
	if !strings.Contains(err.Error(), "só funciona no Windows") {
		t.Fatalf("error = %v", err)
	}
	if len(rep.Confirms) != 0 {
		t.Fatalf("Linux must not ask confirmation: %#v", rep.Confirms)
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("Linux must not run Windows commands: %#v", cmd.Snapshot())
	}
	if len(rep.Completed) != len(DisableUACSteps) {
		t.Fatalf("completed = %#v", rep.Completed)
	}
	for i, step := range rep.Completed {
		if step.Status != job.StatusSkipped {
			t.Fatalf("step %d = %s, want PULADO", i, step.Status)
		}
	}
}

func TestAdjustPowerSetsACAndDCThenReactivates(t *testing.T) {
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	err := AdjustPower(context.Background(), AdjustPowerDeps{Cmd: cmd, Confirm: rep, GOOS: "windows"}, rep)
	if err != nil {
		t.Fatalf("AdjustPower: %v", err)
	}
	if len(rep.Confirms) != 1 {
		t.Fatalf("confirms = %#v", rep.Confirms)
	}

	want := [][]string{
		{"powercfg", "/SETACVALUEINDEX", schemeCurrent, subSleep, standbyIdle, "0"},
		{"powercfg", "/SETDCVALUEINDEX", schemeCurrent, subSleep, standbyIdle, "0"},
		{"powercfg", "/SETACVALUEINDEX", schemeCurrent, subSleep, hibernateIdle, "0"},
		{"powercfg", "/SETDCVALUEINDEX", schemeCurrent, subSleep, hibernateIdle, "0"},
		{"powercfg", "/SETACVALUEINDEX", schemeCurrent, subDisk, diskIdle, "0"},
		{"powercfg", "/SETDCVALUEINDEX", schemeCurrent, subDisk, diskIdle, "0"},
		{"powercfg", "/SETACVALUEINDEX", schemeCurrent, subUSB, usbSelectiveSuspend, "0"},
		{"powercfg", "/SETDCVALUEINDEX", schemeCurrent, subUSB, usbSelectiveSuspend, "0"},
		{"powercfg", "/SETACVALUEINDEX", schemeCurrent, subPCIExpress, aspmSetting, "0"},
		{"powercfg", "/SETDCVALUEINDEX", schemeCurrent, subPCIExpress, aspmSetting, "0"},
		{"powercfg", "/SETACTIVE", schemeCurrent},
	}
	calls := cmd.Snapshot()
	if len(calls) != len(want) {
		t.Fatalf("got %d calls, want %d: %#v", len(calls), len(want), calls)
	}
	for i, expected := range want {
		assertCall(t, calls[i], expected[0], expected[1:]...)
	}

	joined := strings.Join(callLines(calls), "\n")
	if strings.Contains(joined, "VIDEOIDLE") || strings.Contains(joined, "3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e") {
		t.Fatal("must not call VIDEOIDLE or monitor timeout")
	}
	if len(rep.Completed) != len(AdjustPowerSteps) {
		t.Fatalf("completed = %#v", rep.Completed)
	}
	for i, step := range rep.Completed {
		if step.Status != job.StatusOK {
			t.Fatalf("step %d = %s", i, step.Status)
		}
	}
}

func TestAdjustPowerCancelDoesNotRun(t *testing.T) {
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{ConfirmFn: func(string) error {
		return errors.New("operação cancelada pelo usuário")
	}}
	err := AdjustPower(context.Background(), AdjustPowerDeps{Cmd: cmd, Confirm: rep, GOOS: "windows"}, rep)
	if err == nil {
		t.Fatal("cancel must stop AdjustPower")
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("cancel must not run commands: %#v", cmd.Snapshot())
	}
}

func TestAdjustPowerLinuxDoesNotRunWindowsCommands(t *testing.T) {
	cmd := &winops.FakeCommander{}
	rep := &job.RecordingReporter{}
	err := AdjustPower(context.Background(), AdjustPowerDeps{Cmd: cmd, Confirm: rep, GOOS: "linux"}, rep)
	if err == nil {
		t.Fatal("Linux must refuse AdjustPower")
	}
	if !strings.Contains(err.Error(), "só funciona no Windows") {
		t.Fatalf("error = %v", err)
	}
	if len(rep.Confirms) != 0 {
		t.Fatalf("Linux must not ask confirmation: %#v", rep.Confirms)
	}
	if len(cmd.Snapshot()) != 0 {
		t.Fatalf("Linux must not run Windows commands: %#v", cmd.Snapshot())
	}
	for i, step := range rep.Completed {
		if step.Status != job.StatusSkipped {
			t.Fatalf("step %d = %s, want PULADO", i, step.Status)
		}
	}
}

func assertCall(t *testing.T, call winops.Call, name string, args ...string) {
	t.Helper()
	if call.Name != name {
		t.Fatalf("command = %s, want %s (%+v)", call.Name, name, call)
	}
	if len(call.Args) != len(args) {
		t.Fatalf("args = %#v, want %#v", call.Args, args)
	}
	for i, arg := range args {
		if call.Args[i] != arg {
			t.Fatalf("args = %#v, want %#v", call.Args, args)
		}
	}
}

func callLines(calls []winops.Call) []string {
	out := make([]string, len(calls))
	for i, call := range calls {
		out[i] = winops.FormatCmd(call.Name, call.Args)
	}
	return out
}
