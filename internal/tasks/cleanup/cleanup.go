// Package cleanup implements the Limpeza e Performance PC queue.
package cleanup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/runner"
	"prioriza-ops-cli/internal/winops"
)

const (
	// CompanyTarget is the VersionInfo.CompanyName expected by RemoverArquivosEXEAntigos.bat.
	CompanyTarget = "Prioriza Solucoes Tecnologicas"

	defaultWindowsTemp = `C:\Windows\Temp`
	defaultPrefetch    = `C:\Windows\Prefetch`
	defaultUpdateCache = `C:\Windows\SoftwareDistribution\Download`

	adminSkipPrefetch = "Reabra o Prioriza Ops CLI como Administrador para limpar Prefetch e o cache do Windows Update."
)

var oldExeName = regexp.MustCompile(`^[0-9]`)

// Steps are the five steps of the quick cleanup queue.
var Steps = []string{
	"Arquivos Temporários do Usuário",
	"Arquivos Temporários do Windows",
	"Prefetch e cache de download do Windows Update",
	"Limpeza de Cache DNS",
	"Executáveis Antigos Prioriza",
}

// CompanyReader reads VersionInfo.CompanyName. Tests inject metadata.
type CompanyReader interface {
	CompanyName(path string) (string, error)
}

// Recycler sends a file to the Recycle Bin. Tests inject a fake.
type Recycler interface {
	Recycle(path string) error
}

// Input is the operator-chosen Prioriza executable folder.
type Input struct {
	PriorizaExeDir string
	DefaultExeDir  string
}

// Deps injects folders, privilege checks, recycle and version metadata.
type Deps struct {
	Cmd         winops.Commander
	IsAdmin     func() bool
	UserTemp    string
	WindowsTemp string
	Prefetch    string
	UpdateCache string
	Company     CompanyReader
	Recycle     Recycler
	RemoveFile  func(path string) error
}

func (d Deps) cmd() winops.Commander {
	if d.Cmd != nil {
		return d.Cmd
	}
	return winops.OSCommander{}
}

func (d Deps) admin() bool {
	if d.IsAdmin != nil {
		return d.IsAdmin()
	}
	return runner.IsAdmin()
}

func (d Deps) userTemp() string {
	if d.UserTemp != "" {
		return d.UserTemp
	}
	if v := os.Getenv("TEMP"); v != "" {
		return v
	}
	return os.TempDir()
}

func (d Deps) windowsTemp() string {
	if d.WindowsTemp != "" {
		return d.WindowsTemp
	}
	return defaultWindowsTemp
}

func (d Deps) prefetch() string {
	if d.Prefetch != "" {
		return d.Prefetch
	}
	return defaultPrefetch
}

func (d Deps) updateCache() string {
	if d.UpdateCache != "" {
		return d.UpdateCache
	}
	return defaultUpdateCache
}

func (d Deps) company() CompanyReader {
	if d.Company != nil {
		return d.Company
	}
	return osCompanyReader{cmd: d.cmd()}
}

func (d Deps) recycler() Recycler {
	if d.Recycle != nil {
		return d.Recycle
	}
	return osRecycler{cmd: d.cmd()}
}

func (d Deps) removeFile() func(string) error {
	if d.RemoveFile != nil {
		return d.RemoveFile
	}
	return os.Remove
}

// ResolveExeDir strips quotes and falls back to the configured default.
func ResolveExeDir(input, defaultDir string) string {
	folder := winops.StripQuotes(input)
	if folder == "" {
		folder = winops.StripQuotes(defaultDir)
	}
	return folder
}

// MatchesOldPriorizaExe reports whether a file name and company match the bat rule.
func MatchesOldPriorizaExe(name, company string) bool {
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		return false
	}
	if !oldExeName.MatchString(name) {
		return false
	}
	return strings.Contains(strings.ToLower(company), strings.ToLower(CompanyTarget))
}

// Run executes the five cleanup steps. File-level errors are logged and the queue continues.
func Run(ctx context.Context, in Input, deps Deps, r job.Reporter) error {
	if r == nil {
		r = job.NopReporter{}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var stepErrors []string

	if err := ctx.Err(); err != nil {
		return err
	}
	r.BeginStep(0)
	r.Log("[1/5] Limpando Arquivos Temporários do Usuário...")
	removed, failed := cleanFolder(deps.userTemp(), deps, r)
	r.Log(fmt.Sprintf("Temps do usuário: %d removidos, %d em uso/erro.", removed, failed))
	r.CompleteStep(0, job.StatusOK, fmt.Sprintf("%d removidos, %d erros", removed, failed))

	if err := ctx.Err(); err != nil {
		r.CompleteStep(1, job.StatusError, err.Error())
		return err
	}
	r.BeginStep(1)
	r.Log("[2/5] Limpando Arquivos Temporários do Windows...")
	removed, failed = cleanFolder(deps.windowsTemp(), deps, r)
	r.Log(fmt.Sprintf("Temps do Windows: %d removidos, %d em uso/erro.", removed, failed))
	r.CompleteStep(1, job.StatusOK, fmt.Sprintf("%d removidos, %d erros", removed, failed))

	if err := ctx.Err(); err != nil {
		r.CompleteStep(2, job.StatusError, err.Error())
		return err
	}
	r.BeginStep(2)
	r.Log("[3/5] Limpando Prefetch e cache de download do Windows Update...")
	if !deps.admin() {
		r.Log(adminSkipPrefetch)
		r.CompleteStep(2, job.StatusSkipped, adminSkipPrefetch)
	} else {
		prefRemoved, prefFailed := cleanFolder(deps.prefetch(), deps, r)
		cacheRemoved, cacheFailed := cleanFolder(deps.updateCache(), deps, r)
		r.Log(fmt.Sprintf("Prefetch: %d removidos, %d em uso/erro.", prefRemoved, prefFailed))
		r.Log(fmt.Sprintf("Windows Update Download: %d removidos, %d em uso/erro.", cacheRemoved, cacheFailed))
		r.CompleteStep(2, job.StatusOK, fmt.Sprintf("%d removidos, %d erros", prefRemoved+cacheRemoved, prefFailed+cacheFailed))
	}

	if err := ctx.Err(); err != nil {
		r.CompleteStep(3, job.StatusError, err.Error())
		return err
	}
	r.BeginStep(3)
	r.Log("[4/5] Limpando Cache DNS...")
	if err := flushDNS(ctx, deps, r); err != nil {
		r.Log("Falha ao limpar cache DNS: " + err.Error())
		r.CompleteStep(3, job.StatusError, err.Error())
		stepErrors = append(stepErrors, Steps[3])
	} else {
		r.CompleteStep(3, job.StatusOK, "")
	}

	if err := ctx.Err(); err != nil {
		r.CompleteStep(4, job.StatusError, err.Error())
		return err
	}
	r.BeginStep(4)
	r.Log("[5/5] Removendo executáveis antigos da Prioriza...")
	folder := ResolveExeDir(in.PriorizaExeDir, in.DefaultExeDir)
	recycled, exeFailed, exeErr := recycleOldExes(folder, deps, r)
	if exeErr != nil {
		r.Log(exeErr.Error())
		r.CompleteStep(4, job.StatusError, exeErr.Error())
		stepErrors = append(stepErrors, Steps[4])
	} else {
		r.Log(fmt.Sprintf("Executáveis Prioriza: %d enviados à Lixeira, %d erros.", recycled, exeFailed))
		r.CompleteStep(4, job.StatusOK, fmt.Sprintf("%d na Lixeira, %d erros", recycled, exeFailed))
	}

	if len(stepErrors) > 0 {
		return fmt.Errorf("limpeza concluída com erro em: %s", strings.Join(stepErrors, ", "))
	}
	return nil
}

func cleanFolder(root string, deps Deps, r job.Reporter) (removed, failed int) {
	if root == "" || !winops.DirExists(root) {
		r.Log("Pasta ausente: " + root)
		return 0, 0
	}
	r.Log("Pasta: " + root)
	return winops.CleanDirFiles(root, deps.removeFile(), func(path string, err error) {
		r.Log("Aviso ao acessar " + path + ": " + err.Error())
	}, func(path string, err error) {
		r.Log("Arquivo em uso ou inacessível: " + path + " (" + err.Error() + ")")
	})
}

func flushDNS(ctx context.Context, deps Deps, r job.Reporter) error {
	res, err := deps.cmd().Run(ctx, "ipconfig", []string{"/flushdns"}, winops.Options{})
	if out := winops.Combined(res); out != "" {
		r.Log(out)
	}
	if err != nil {
		return err
	}
	return nil
}

func recycleOldExes(folder string, deps Deps, r job.Reporter) (recycled, failed int, err error) {
	if folder == "" {
		return 0, 0, fmt.Errorf("informe a pasta dos executáveis Prioriza")
	}
	if !winops.DirExists(folder) {
		return 0, 0, fmt.Errorf("a pasta %s não existe", folder)
	}
	r.Log("Pasta dos executáveis: " + folder)

	entries, readErr := os.ReadDir(folder)
	if readErr != nil {
		return 0, 0, fmt.Errorf("não foi possível ler %s: %w", folder, readErr)
	}

	company := deps.company()
	bin := deps.recycler()
	found := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.EqualFold(filepath.Ext(name), ".exe") || !oldExeName.MatchString(name) {
			continue
		}
		path := filepath.Join(folder, name)
		info, infoErr := company.CompanyName(path)
		if infoErr != nil {
			failed++
			r.Log("Erro ao ler CompanyName de " + name + ": " + infoErr.Error())
			continue
		}
		if !MatchesOldPriorizaExe(name, info) {
			continue
		}
		found++
		if recErr := bin.Recycle(path); recErr != nil {
			failed++
			r.Log("Erro ao enviar " + name + " para a Lixeira: " + recErr.Error())
			continue
		}
		recycled++
		r.Log("[LIXEIRA] " + name)
	}
	if found == 0 && recycled == 0 && failed == 0 {
		r.Log("Nenhum executável iniciando com números e da empresa solicitada foi encontrado.")
	}
	return recycled, failed, nil
}
