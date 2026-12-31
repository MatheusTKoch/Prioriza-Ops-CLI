package winops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveOpenSSLPrefersCertDir(t *testing.T) {
	certDir := t.TempDir()
	configDir := t.TempDir()
	certSSL := filepath.Join(certDir, "openssl.exe")
	cfgSSL := filepath.Join(configDir, "openssl.exe")
	if err := os.WriteFile(certSSL, []byte("cert"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgSSL, []byte("cfg"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveOpenSSL(certDir, cfgSSL)
	if err != nil {
		t.Fatalf("ResolveOpenSSL: %v", err)
	}
	if got != certSSL {
		t.Fatalf("got %q, want cert dir openssl %q", got, certSSL)
	}
}

func TestResolveOpenSSLFallsBackToConfig(t *testing.T) {
	certDir := t.TempDir()
	configDir := t.TempDir()
	cfgSSL := filepath.Join(configDir, "openssl.exe")
	if err := os.WriteFile(cfgSSL, []byte("cfg"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveOpenSSL(certDir, cfgSSL)
	if err != nil {
		t.Fatalf("ResolveOpenSSL: %v", err)
	}
	if got != cfgSSL {
		t.Fatalf("got %q, want config openssl %q", got, cfgSSL)
	}
}

func TestResolveOpenSSLMissing(t *testing.T) {
	_, err := ResolveOpenSSL(t.TempDir(), filepath.Join(t.TempDir(), "missing-openssl.exe"))
	if err == nil {
		t.Fatal("expected error when openssl is missing")
	}
}

func TestRedactPassArgs(t *testing.T) {
	got := RedactPassArgs([]string{"pkcs12", "-passin", "pass:segredo", "-passout", "pass:nova"})
	want := []string{"pkcs12", "-passin", "pass:***", "-passout", "pass:***"}
	if len(got) != len(want) {
		t.Fatalf("len %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("arg %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRedactPassArgsHidesFirebirdPassword(t *testing.T) {
	got := RedactPassArgs([]string{"gfix.exe", "-mend", "-USER", "SYSDBA", "-PASS", "masterkey", "loja_.FDB"})
	joined := FormatCmd("gfix.exe", got[1:])
	if strings.Contains(joined, "masterkey") {
		t.Fatalf("command log leaked password: %s", joined)
	}
	if got[5] != "***" {
		t.Fatalf("password arg = %q, want ***", got[5])
	}
}

func TestResolveToolPrefersExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "psql.exe")
	if err := os.WriteFile(exe, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ResolveTool(dir, "psql"); got != exe {
		t.Fatalf("ResolveTool = %q, want %q", got, exe)
	}
}

func TestStripQuotes(t *testing.T) {
	if got := StripQuotes(`"C:\Prioriza\exe"`); got != `C:\Prioriza\exe` {
		t.Fatalf("StripQuotes = %q", got)
	}
}
