package certs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/winops"
)

const tempPEMName = "certificado_temp.pem"

// ConvertSteps are the steps of Convert PFX legado.
var ConvertSteps = []string{
	"Extrair dados do certificado original",
	"Gerar certificado compatível",
	"Remover arquivo temporário",
}

// CSRSteps are the steps of CSR Banrisul.
var CSRSteps = []string{
	"Gerar CSR Banrisul",
}

// SicoobSteps are the steps of Renovar Arquivos Boleto Sicoob.
var SicoobSteps = []string{
	"Gerar Certificado.pem",
	"Gerar Certificado.crt",
	"Gerar Certificado.key",
}

// Deps injects the OpenSSL command runner.
type Deps struct {
	Cmd winops.Commander
}

func (d Deps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

// ConvertInput is the runtime input for legacy PFX conversion.
type ConvertInput struct {
	CertDir      string
	OriginalName string
	OutputName   string
	Password     string
	NewPassword  string
	OpenSSLPath  string
	ConfigSSL    string
}

// CSRInput is the runtime input for Banrisul CSR generation.
type CSRInput struct {
	CNPJ        string
	OpenSSLPath string
	KeyPath     string
	OutputPath  string
	ConfigSSL   string
}

// SicoobInput is the runtime input for Sicoob boleto file renewal.
type SicoobInput struct {
	PFXPath   string
	OutputDir string
	Password  string
	ConfigSSL string
}

// ConvertPFX converts a modern PFX into the legacy PBE-SHA1-3DES format.
func ConvertPFX(ctx context.Context, in ConvertInput, deps Deps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	in.CertDir = winops.StripQuotes(in.CertDir)
	in.OriginalName = winops.StripQuotes(in.OriginalName)
	in.OutputName = winops.StripQuotes(in.OutputName)
	if in.OriginalName == "" {
		in.OriginalName = "original.pfx"
	}
	if in.OutputName == "" {
		in.OutputName = "certificado_compativel.pfx"
	}
	if in.CertDir == "" || !winops.DirExists(in.CertDir) {
		return fmt.Errorf("pasta do certificado não encontrada: %s", in.CertDir)
	}
	original := filepath.Join(in.CertDir, in.OriginalName)
	if !winops.FileExists(original) {
		return fmt.Errorf("arquivo %s não encontrado em %s", in.OriginalName, in.CertDir)
	}
	if in.Password == "" {
		return fmt.Errorf("senha atual do certificado é obrigatória")
	}
	if in.NewPassword == "" {
		return fmt.Errorf("nova senha do certificado é obrigatória")
	}

	openssl := in.OpenSSLPath
	if openssl == "" {
		resolved, err := winops.ResolveOpenSSL(in.CertDir, in.ConfigSSL)
		if err != nil {
			return err
		}
		openssl = resolved
	}

	tempPEM := filepath.Join(in.CertDir, tempPEMName)
	defer func() {
		_ = os.Remove(tempPEM)
	}()

	cmd := deps.cmd()

	r.BeginStep(0)
	r.Log("[1/3] Extraindo dados do certificado original...")
	extractArgs := []string{"pkcs12", "-in", in.OriginalName, "-out", tempPEMName, "-nodes", "-passin", "pass:" + in.Password}
	if err := runOpenSSL(ctx, cmd, r, openssl, extractArgs, in.CertDir, in.Password, in.NewPassword); err != nil {
		r.CompleteStep(0, job.StatusError, "falha ao extrair o certificado")
		r.BeginStep(2)
		cleanupTemp(tempPEM, r)
		r.CompleteStep(2, job.StatusOK, "temporário removido")
		return fmt.Errorf("falha ao extrair o certificado. Verifique a senha ou o arquivo")
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/3] Gerando o novo certificado com criptografia compatível...")
	exportArgs := []string{
		"pkcs12", "-export",
		"-in", tempPEMName,
		"-out", in.OutputName,
		"-keypbe", "PBE-SHA1-3DES",
		"-certpbe", "PBE-SHA1-3DES",
		"-macalg", "sha1",
		"-passout", "pass:" + in.NewPassword,
	}
	if err := runOpenSSL(ctx, cmd, r, openssl, exportArgs, in.CertDir, in.Password, in.NewPassword); err != nil {
		r.CompleteStep(1, job.StatusError, "falha ao gerar o arquivo compatível")
		r.BeginStep(2)
		cleanupTemp(tempPEM, r)
		r.CompleteStep(2, job.StatusOK, "temporário removido")
		return fmt.Errorf("falha ao gerar o arquivo compatível")
	}
	r.CompleteStep(1, job.StatusOK, "")

	r.BeginStep(2)
	r.Log("[3/3] Removendo arquivos temporários de segurança...")
	cleanupTemp(tempPEM, r)
	r.CompleteStep(2, job.StatusOK, "")
	r.Log("Arquivo gerado em: " + filepath.Join(in.CertDir, in.OutputName))
	return nil
}

// GenerateCSR writes a Banrisul CSR TXT with OpenSSL.
func GenerateCSR(ctx context.Context, in CSRInput, deps Deps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	in.CNPJ = winops.StripQuotes(in.CNPJ)
	in.KeyPath = winops.StripQuotes(in.KeyPath)
	in.OutputPath = winops.StripQuotes(in.OutputPath)
	in.OpenSSLPath = winops.StripQuotes(in.OpenSSLPath)
	if in.CNPJ == "" {
		return fmt.Errorf("CNPJ é obrigatório")
	}
	if in.KeyPath == "" {
		in.KeyPath = "PrivKey_ApiPix_Desenv_Banrisul.pem"
	}
	if in.OutputPath == "" {
		in.OutputPath = "CSR_ApiPix_Desenv_" + in.CNPJ + ".txt"
	}
	if !winops.FileExists(in.KeyPath) {
		return fmt.Errorf("chave privada não encontrada: %s", in.KeyPath)
	}

	openssl, err := winops.ResolveOpenSSLInput(filepath.Dir(in.KeyPath), in.OpenSSLPath, in.ConfigSSL)
	if err != nil {
		return err
	}

	r.BeginStep(0)
	r.Log("[1/1] Gerando CSR Banrisul...")
	args := []string{"req", "-new", "-key", in.KeyPath, "-subj", "/C=BR/CN=" + in.CNPJ, "-out", in.OutputPath, "-sha256"}
	if err := runOpenSSL(ctx, deps.cmd(), r, openssl, args, "", ""); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return fmt.Errorf("falha ao gerar CSR: %w", err)
	}
	r.Log("CSR gerado em: " + in.OutputPath)
	r.CompleteStep(0, job.StatusOK, in.OutputPath)
	return nil
}

// RenewSicoob extracts PEM, CRT and KEY files from a PFX.
func RenewSicoob(ctx context.Context, in SicoobInput, deps Deps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	in.PFXPath = winops.StripQuotes(in.PFXPath)
	in.OutputDir = winops.StripQuotes(in.OutputDir)
	if in.PFXPath == "" || !winops.FileExists(in.PFXPath) {
		return fmt.Errorf("arquivo PFX não encontrado: %s", in.PFXPath)
	}
	if in.OutputDir == "" || !winops.DirExists(in.OutputDir) {
		return fmt.Errorf("pasta de saída não encontrada: %s", in.OutputDir)
	}
	if in.Password == "" {
		return fmt.Errorf("senha do certificado é obrigatória")
	}

	openssl, err := winops.ResolveOpenSSL(filepath.Dir(in.PFXPath), in.ConfigSSL)
	if err != nil {
		return err
	}

	cmd := deps.cmd()
	pass := []string{"-passin", "pass:" + in.Password}

	r.BeginStep(0)
	r.Log("[1/3] Gerando PEM...")
	pemOut := filepath.Join(in.OutputDir, "Certificado.pem")
	pemArgs := append([]string{"pkcs12", "-in", in.PFXPath}, append(pass, "-nokeys", "-out", pemOut)...)
	if err := runOpenSSL(ctx, cmd, r, openssl, pemArgs, "", in.Password); err != nil {
		r.CompleteStep(0, job.StatusError, err.Error())
		return fmt.Errorf("falha ao gerar Certificado.pem")
	}
	r.CompleteStep(0, job.StatusOK, "")

	r.BeginStep(1)
	r.Log("[2/3] Gerando CRT...")
	crtOut := filepath.Join(in.OutputDir, "Certificado.crt")
	crtArgs := append([]string{"pkcs12", "-in", in.PFXPath}, append(pass, "-clcerts", "-nokeys", "-out", crtOut)...)
	if err := runOpenSSL(ctx, cmd, r, openssl, crtArgs, "", in.Password); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return fmt.Errorf("falha ao gerar Certificado.crt")
	}
	r.CompleteStep(1, job.StatusOK, "")

	r.BeginStep(2)
	r.Log("[3/3] Gerando KEY...")
	keyOut := filepath.Join(in.OutputDir, "Certificado.key")
	keyArgs := append([]string{"pkcs12", "-in", in.PFXPath}, append(pass, "-nocerts", "-nodes", "-out", keyOut)...)
	if err := runOpenSSL(ctx, cmd, r, openssl, keyArgs, "", in.Password); err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return fmt.Errorf("falha ao gerar Certificado.key")
	}
	r.CompleteStep(2, job.StatusOK, "")
	r.Log("Arquivos gerados em: " + in.OutputDir)
	return nil
}

func runOpenSSL(ctx context.Context, cmd winops.Commander, r job.Reporter, openssl string, args []string, dir string, secrets ...string) error {
	r.Log(winops.FormatCmd(openssl, args))
	res, err := cmd.Run(ctx, openssl, args, winops.Options{Dir: dir})
	if out := winops.RedactSecrets(winops.Combined(res), secrets...); out != "" {
		r.Log(out)
	}
	return err
}

func cleanupTemp(path string, r job.Reporter) {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		r.Log("Aviso ao remover temporário: " + err.Error())
		return
	}
	r.Log("Arquivo temporário removido.")
}
