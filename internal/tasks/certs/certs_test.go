package certs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

func TestConvertPFXCleansTempPEMOnFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "original.pfx"), []byte("pfx"), 0o644); err != nil {
		t.Fatal(err)
	}
	openssl := filepath.Join(dir, "openssl.exe")
	if err := os.WriteFile(openssl, []byte("ssl"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := &winops.FakeCommander{Handler: func(_ string, args []string, opts winops.Options) (winops.Result, error) {
		joined := strings.Join(args, " ")
		if strings.Contains(joined, "-nodes") {
			if err := os.WriteFile(filepath.Join(opts.Dir, tempPEMName), []byte("pem-secret"), 0o600); err != nil {
				return winops.Result{}, err
			}
			return winops.Result{}, nil
		}
		return winops.Result{Stderr: "export failed"}, errString("export failed")
	}}

	rep := &job.RecordingReporter{}
	err := ConvertPFX(context.Background(), ConvertInput{
		CertDir:      dir,
		OriginalName: "original.pfx",
		OutputName:   "certificado_compativel.pfx",
		Password:     "senha-atual",
		NewPassword:  "senha-nova",
	}, Deps{Cmd: cmd}, rep)
	if err == nil {
		t.Fatal("expected export failure")
	}
	if winops.FileExists(filepath.Join(dir, tempPEMName)) {
		t.Fatal("temp PEM must be deleted after failure")
	}
	for _, line := range rep.Logs {
		if strings.Contains(line, "senha-atual") || strings.Contains(line, "senha-nova") {
			t.Fatalf("password leaked in log: %q", line)
		}
	}
}

func TestConvertPFXUsesCertDirOpenSSL(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "original.pfx"), []byte("pfx"), 0o644); err != nil {
		t.Fatal(err)
	}
	certSSL := filepath.Join(dir, "openssl.exe")
	if err := os.WriteFile(certSSL, []byte("ssl"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgSSL := filepath.Join(t.TempDir(), "openssl.exe")
	if err := os.WriteFile(cfgSSL, []byte("cfg"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := &winops.FakeCommander{Handler: func(_ string, args []string, opts winops.Options) (winops.Result, error) {
		if strings.Contains(strings.Join(args, " "), "-nodes") {
			_ = os.WriteFile(filepath.Join(opts.Dir, tempPEMName), []byte("pem"), 0o600)
		}
		return winops.Result{}, nil
	}}
	if err := ConvertPFX(context.Background(), ConvertInput{
		CertDir:     dir,
		Password:    "a",
		NewPassword: "b",
		ConfigSSL:   cfgSSL,
	}, Deps{Cmd: cmd}, &job.RecordingReporter{}); err != nil {
		t.Fatalf("ConvertPFX: %v", err)
	}
	calls := cmd.Snapshot()
	if len(calls) == 0 || calls[0].Name != certSSL {
		t.Fatalf("expected cert dir openssl, got %#v", calls)
	}
}

func TestSicoobFallsBackToConfigOpenSSL(t *testing.T) {
	dir := t.TempDir()
	pfx := filepath.Join(dir, "loja.pfx")
	if err := os.WriteFile(pfx, []byte("pfx"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgSSL := filepath.Join(t.TempDir(), "openssl.exe")
	if err := os.WriteFile(cfgSSL, []byte("cfg"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := &winops.FakeCommander{}
	if err := RenewSicoob(context.Background(), SicoobInput{
		PFXPath:   pfx,
		OutputDir: dir,
		Password:  "segredo",
		ConfigSSL: cfgSSL,
	}, Deps{Cmd: cmd}, &job.RecordingReporter{}); err != nil {
		t.Fatalf("RenewSicoob: %v", err)
	}
	calls := cmd.Snapshot()
	if len(calls) != 3 {
		t.Fatalf("got %d openssl calls, want 3", len(calls))
	}
	for _, call := range calls {
		if call.Name != cfgSSL {
			t.Fatalf("expected config openssl, got %q", call.Name)
		}
		for _, arg := range call.Args {
			if strings.Contains(arg, "segredo") && !strings.HasPrefix(arg, "pass:") {
				t.Fatalf("unexpected password arg form: %q", arg)
			}
		}
	}
}

func TestGenerateCSR(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "PrivKey_ApiPix_Desenv_Banrisul.pem")
	if err := os.WriteFile(key, []byte("key"), 0o644); err != nil {
		t.Fatal(err)
	}
	ssl := filepath.Join(dir, "openssl.exe")
	if err := os.WriteFile(ssl, []byte("ssl"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "CSR_ApiPix_Desenv_123.txt")
	cmd := &winops.FakeCommander{}
	if err := GenerateCSR(context.Background(), CSRInput{
		CNPJ:       "123",
		KeyPath:    key,
		OutputPath: out,
		ConfigSSL:  filepath.Join(t.TempDir(), "missing.exe"),
	}, Deps{Cmd: cmd}, &job.RecordingReporter{}); err != nil {
		t.Fatalf("GenerateCSR: %v", err)
	}
	calls := cmd.Snapshot()
	if len(calls) != 1 || calls[0].Name != ssl {
		t.Fatalf("CSR should use openssl from key folder: %#v", calls)
	}
}

type errString string

func (e errString) Error() string { return string(e) }
