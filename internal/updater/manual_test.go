package updater

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestCheckAndApplyNewerReleaseSwaps(t *testing.T) {
	payload := []byte("manual-linux-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.2.0")

	got, err := CheckAndApply(context.Background(), env.options("0.1.0", nil))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Updated || !got.RestartRequested {
		t.Fatalf("result = %+v, want updated restart", got)
	}
	assertFileContent(t, env.exePath, payload)
	assertFileContent(t, env.exePath+".old", []byte("old-binary"))
}

func TestCheckAndApplyDevRefusesWithoutReplacing(t *testing.T) {
	payload := []byte("should-not-apply")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v9.9.9")

	got, err := CheckAndApply(context.Background(), env.options("dev", func(string, []string) error {
		t.Fatal("dev builds must not restart")
		return nil
	}))
	if err == nil {
		t.Fatal("expected dev refusal")
	}
	if !got.RefusedDev {
		t.Fatalf("result = %+v, want RefusedDev", got)
	}
	if !strings.Contains(err.Error(), "dev") {
		t.Fatalf("error = %v", err)
	}
	assertFileContent(t, env.exePath, []byte("old-binary"))
	if _, statErr := os.Stat(env.exePath + ".old"); !os.IsNotExist(statErr) {
		t.Fatal("dev refusal must not create .old")
	}
}

func TestCheckAndApplyAlreadyCurrentDoesNotSwap(t *testing.T) {
	payload := []byte("same-version-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.1.0")

	got, err := CheckAndApply(context.Background(), env.options("0.1.0", func(string, []string) error {
		t.Fatal("same version must not restart")
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !got.AlreadyCurrent || got.Updated {
		t.Fatalf("result = %+v, want already current", got)
	}
	assertFileContent(t, env.exePath, []byte("old-binary"))
}
