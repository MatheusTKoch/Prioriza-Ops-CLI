package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"prioriza-ops-cli/internal/config"
	"prioriza-ops-cli/internal/job"
	"prioriza-ops-cli/internal/runner"
	"prioriza-ops-cli/internal/tasks/certs"
	"prioriza-ops-cli/internal/tasks/cleanup"
	"prioriza-ops-cli/internal/tasks/firebird"
	"prioriza-ops-cli/internal/tasks/monitor"
	"prioriza-ops-cli/internal/tasks/pg"
	"prioriza-ops-cli/internal/tasks/windows"
	"prioriza-ops-cli/internal/updater"
	"prioriza-ops-cli/internal/winops"
)

// RuntimeDeps are injectable collaborators for real Utilitários jobs.
type RuntimeDeps struct {
	Cmd             winops.Commander
	Ports           winops.PortChecker
	Now             func() time.Time
	ExeDir          string
	IsAdmin         func() bool
	GOOS            string
	CleanupUserTemp string
	CleanupWinTemp  string
	CleanupPrefetch string
	CleanupWUCache  string
	CleanupCompany  cleanup.CompanyReader
	CleanupRecycle  cleanup.Recycler
	CleanupRemove   func(path string) error
	UpdateChecker   *updater.Checker
	UpdateHTTP      updater.HTTPDoer
	UpdateFS        updater.FS
	UpdateGOOS      string
	UpdateGOARCH    string
	UpdateExePath   string
	UpdateArgs      []string
	UpdateTimeout   time.Duration
	UpdateBaseURL   string
	UpdateRestart   updater.RestartFunc
}

func defaultDeps() RuntimeDeps {
	return RuntimeDeps{
		Cmd:   winops.OSCommander{},
		Ports: winops.TCPPortChecker{},
		Now:   time.Now,
	}
}

type jobInputs struct {
	CertAction     string
	MonitorDir     string
	CertDir        string
	OriginalName   string
	OutputName     string
	Password       string
	NewPassword    string
	CNPJ           string
	OpenSSLPath    string
	KeyPath        string
	CSROut         string
	PFXPath        string
	OutputDir      string
	DBName         string
	DumpPath       string
	DestDir        string
	SQLBackupDir   string
	PGHost         string
	PGPort         string
	PGUser         string
	PGPassword     string
	FBDatabase     string
	FBDataDir      string
	FBUser         string
	FBPassword     string
	ConfirmName    string
	PriorizaExeDir string
}

type jobReporter struct {
	inner   Reporter
	secrets []string
	file    *os.File
}

func (j jobReporter) Log(line string) {
	safe := winops.RedactSecrets(line, j.secrets...)
	if j.inner != nil {
		j.inner.Log(safe)
	}
	if j.file != nil {
		_, _ = fmt.Fprintln(j.file, safe)
	}
}

func (j jobReporter) BeginStep(index int) {
	if j.inner != nil {
		j.inner.BeginStep(index)
	}
}

func (j jobReporter) CompleteStep(index int, status job.Status, detail string) {
	if j.inner != nil {
		j.inner.CompleteStep(index, StepStatus(status), winops.RedactSecrets(detail, j.secrets...))
	}
	if j.file != nil {
		_, _ = fmt.Fprintf(j.file, "etapa %d: %s %s\n", index+1, status, winops.RedactSecrets(detail, j.secrets...))
	}
}

func (j jobReporter) WaitConfirm(ctx context.Context, message string) error {
	if c, ok := j.inner.(Confirmer); ok {
		return c.WaitConfirm(ctx, message)
	}
	return nil
}

func adaptReporter(r Reporter, file *os.File, secrets ...string) jobReporter {
	return jobReporter{inner: r, file: file, secrets: secrets}
}

func openExecLog(logsDir, jobID string, now time.Time) (*os.File, string, error) {
	if logsDir == "" {
		return nil, "", nil
	}
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, "", fmt.Errorf("criar pasta de logs: %w", err)
	}
	name := now.Format("20060102-150405") + "-" + jobID + ".log"
	path := filepath.Join(logsDir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, "", fmt.Errorf("criar log: %w", err)
	}
	return f, path, nil
}

func jobNeedsPrompt(item MenuItem) bool {
	switch item.ID {
	case "certs-pfx-csr", "monitor", "sicoob-boleto", "cleanup-quick":
		return true
	default:
		return isBancosItem(item)
	}
}

func isCleanupItem(item MenuItem) bool {
	return item.ID == "cleanup-quick"
}

func isLimpezaPerfItem(item MenuItem) bool {
	switch item.ID {
	case "disable-uac", "adjust-power":
		return true
	default:
		return false
	}
}

func hostGOOS(deps RuntimeDeps) string {
	if deps.GOOS != "" {
		return deps.GOOS
	}
	return runtime.GOOS
}

func isBancosItem(item MenuItem) bool {
	switch item.ID {
	case "pg-backup-dump", "pg-backup-sql", "pg-restore", "fb-repair", "fb-sanitize":
		return true
	default:
		return false
	}
}

func isDestructiveBancos(item MenuItem) bool {
	switch item.ID {
	case "pg-restore", "fb-repair", "fb-sanitize":
		return true
	default:
		return false
	}
}

func bancosConfirmExpected(item MenuItem, in jobInputs) string {
	switch item.ID {
	case "pg-restore":
		return strings.TrimSpace(in.DBName)
	case "fb-repair":
		return winops.BaseName(in.FBDatabase)
	case "fb-sanitize":
		return strings.TrimSpace(in.DBName)
	default:
		return ""
	}
}

func bancosWarning(item MenuItem, in jobInputs) string {
	switch item.ID {
	case "pg-restore":
		return "ATENÇÃO: a restauração APAGA e recria o banco \"" + in.DBName + "\". Todas as conexões serão encerradas. Digite o nome do banco de destino para confirmar."
	case "fb-repair":
		return "ATENÇÃO: gfix -mend repara o banco \"" + winops.BaseName(in.FBDatabase) + "\" e pode causar perda de dados. Digite o nome do arquivo do banco para confirmar."
	case "fb-sanitize":
		return "ATENÇÃO: o saneamento apaga registros, zera XMLs/imagens e gera um banco novo a partir de \"" + in.DBName + "\". Digite o nome do banco (sem .FDB) para confirmar."
	default:
		return ""
	}
}

func buildUtilJob(item MenuItem, cfg config.Config, deps RuntimeDeps, in jobInputs, logsDir string) Job {
	if deps.Cmd == nil {
		deps = defaultDeps()
	}
	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}

	switch item.ID {
	case "pg-config":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), pg.ApplySteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return pg.ApplyConfig(ctx, cfg, pg.ApplyDeps{
						Cmd:     deps.Cmd,
						Ports:   deps.Ports,
						Now:     deps.Now,
						Confirm: jr,
					}, jr)
				})
			},
		}
	case "pg-firewall":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), pg.FirewallSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return pg.ApplyFirewall(ctx, cfg, pg.FirewallDeps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "certs-pfx-csr":
		if in.CertAction == "csr" {
			return Job{
				Title: "Gerar CSR Banrisul",
				Steps: append([]string(nil), certs.CSRSteps...),
				Run: func(ctx context.Context, r Reporter) error {
					return runLogged(logsDir, "certs-csr", now(), r, nil, func(jr jobReporter) error {
						return certs.GenerateCSR(ctx, certs.CSRInput{
							CNPJ:        in.CNPJ,
							OpenSSLPath: in.OpenSSLPath,
							KeyPath:     in.KeyPath,
							OutputPath:  in.CSROut,
							ConfigSSL:   cfg.OpenSSL,
						}, certs.Deps{Cmd: deps.Cmd}, jr)
					})
				},
			}
		}
		return Job{
			Title: "Converter PFX legado",
			Steps: append([]string(nil), certs.ConvertSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, "certs-pfx", now(), r, []string{in.Password, in.NewPassword}, func(jr jobReporter) error {
					return certs.ConvertPFX(ctx, certs.ConvertInput{
						CertDir:      in.CertDir,
						OriginalName: in.OriginalName,
						OutputName:   in.OutputName,
						Password:     in.Password,
						NewPassword:  in.NewPassword,
						ConfigSSL:    cfg.OpenSSL,
					}, certs.Deps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "monitor":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), monitor.InstallSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return monitor.Install(ctx, cfg, in.MonitorDir, monitor.InstallDeps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "sicoob-boleto":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), certs.SicoobSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, []string{in.Password}, func(jr jobReporter) error {
					return certs.RenewSicoob(ctx, certs.SicoobInput{
						PFXPath:   in.PFXPath,
						OutputDir: in.OutputDir,
						Password:  in.Password,
						ConfigSSL: cfg.OpenSSL,
					}, certs.Deps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "optimize-time":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), windows.OptimizeSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return windows.Optimize(ctx, windows.OptimizeDeps{
						Cmd: deps.Cmd,
						Now: deps.Now,
					}, jr)
				})
			},
		}
	default:
		return StubJob(item)
	}
}

func buildLimpezaPerfJob(item MenuItem, deps RuntimeDeps, logsDir string) Job {
	if deps.Cmd == nil {
		deps = defaultDeps()
	}
	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}
	goos := hostGOOS(deps)

	switch item.ID {
	case "disable-uac":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), windows.DisableUACSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return windows.DisableUAC(ctx, windows.DisableUACDeps{
						Cmd:     deps.Cmd,
						Confirm: jr,
						GOOS:    goos,
					}, jr)
				})
			},
		}
	case "adjust-power":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), windows.AdjustPowerSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
					return windows.AdjustPower(ctx, windows.AdjustPowerDeps{
						Cmd:     deps.Cmd,
						Confirm: jr,
						GOOS:    goos,
					}, jr)
				})
			},
		}
	default:
		return StubJob(item)
	}
}

func buildCleanupJob(item MenuItem, cfg config.Config, deps RuntimeDeps, in jobInputs, logsDir string) Job {
	if deps.Cmd == nil {
		deps = defaultDeps()
	}
	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}
	isAdmin := deps.IsAdmin
	if isAdmin == nil {
		isAdmin = runner.IsAdmin
	}
	return Job{
		Title: item.Label,
		Steps: append([]string(nil), cleanup.Steps...),
		Run: func(ctx context.Context, r Reporter) error {
			return runLogged(logsDir, item.ID, now(), r, nil, func(jr jobReporter) error {
				return cleanup.Run(ctx, cleanup.Input{
					PriorizaExeDir: in.PriorizaExeDir,
					DefaultExeDir:  cfg.PriorizaExeDir,
				}, cleanup.Deps{
					Cmd:         deps.Cmd,
					IsAdmin:     isAdmin,
					UserTemp:    deps.CleanupUserTemp,
					WindowsTemp: deps.CleanupWinTemp,
					Prefetch:    deps.CleanupPrefetch,
					UpdateCache: deps.CleanupWUCache,
					Company:     deps.CleanupCompany,
					Recycle:     deps.CleanupRecycle,
					RemoveFile:  deps.CleanupRemove,
				}, jr)
			})
		},
	}
}

func runLogged(logsDir, jobID string, now time.Time, r Reporter, secrets []string, fn func(jobReporter) error) error {
	file, path, err := openExecLog(logsDir, jobID, now)
	if err != nil {
		if r != nil {
			r.Log(err.Error())
		}
	}
	if file != nil {
		defer file.Close()
	}
	jr := adaptReporter(r, file, secrets...)
	if path != "" {
		jr.Log("Log desta execução: " + path)
	}
	runErr := fn(jr)
	if runErr != nil {
		jr.Log("erro: " + runErr.Error())
	} else {
		jr.Log("execução concluída")
	}
	return runErr
}

func isUtilitariosItem(item MenuItem) bool {
	switch item.ID {
	case "pg-config", "pg-firewall", "certs-pfx-csr", "monitor", "sicoob-boleto", "optimize-time":
		return true
	default:
		return false
	}
}

func pgConnFromInputs(cfg config.Config, in jobInputs) pg.Conn {
	port := cfg.Postgres.Port
	if parsed, err := strconv.Atoi(strings.TrimSpace(in.PGPort)); err == nil && parsed > 0 {
		port = parsed
	}
	host := strings.TrimSpace(in.PGHost)
	if host == "" {
		host = cfg.Postgres.Host
	}
	user := strings.TrimSpace(in.PGUser)
	if user == "" {
		user = cfg.Postgres.User
	}
	password := in.PGPassword
	if password == "" {
		password = cfg.Postgres.Password
	}
	return pg.Conn{
		Bin:      cfg.Postgres.Bin,
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
	}
}

func fbAuthFromInputs(cfg config.Config, in jobInputs) firebird.Auth {
	user := strings.TrimSpace(in.FBUser)
	if user == "" {
		user = cfg.Firebird.User
	}
	password := in.FBPassword
	if password == "" {
		password = cfg.Firebird.Password
	}
	return firebird.Auth{Bin: cfg.Firebird.Bin, User: user, Password: password}
}

func buildBancosJob(item MenuItem, cfg config.Config, deps RuntimeDeps, in jobInputs, logsDir, exeDir string) Job {
	if deps.Cmd == nil {
		deps = defaultDeps()
	}
	now := time.Now
	if deps.Now != nil {
		now = deps.Now
	}
	if exeDir == "" {
		exeDir = deps.ExeDir
	}

	switch item.ID {
	case "pg-backup-dump":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), pg.DumpBackupSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				conn := pgConnFromInputs(cfg, in)
				return runLogged(logsDir, item.ID, now(), r, []string{conn.Password}, func(jr jobReporter) error {
					dest := in.DestDir
					if dest == "" {
						dest = exeDir
					}
					return pg.BackupDump(ctx, cfg, pg.DumpBackupInput{
						Conn:    conn,
						DBName:  in.DBName,
						DestDir: dest,
					}, pg.DumpBackupDeps{Cmd: deps.Cmd, Now: deps.Now}, jr)
				})
			},
		}
	case "pg-backup-sql":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), pg.SQLBackupSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				conn := pgConnFromInputs(cfg, in)
				return runLogged(logsDir, item.ID, now(), r, []string{conn.Password}, func(jr jobReporter) error {
					return pg.BackupSQL(ctx, cfg, pg.SQLBackupInput{
						Conn:      conn,
						DBName:    in.DBName,
						BackupDir: in.SQLBackupDir,
					}, pg.SQLBackupDeps{Cmd: deps.Cmd, Now: deps.Now}, jr)
				})
			},
		}
	case "pg-restore":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), pg.RestoreSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				conn := pgConnFromInputs(cfg, in)
				return runLogged(logsDir, item.ID, now(), r, []string{conn.Password}, func(jr jobReporter) error {
					return pg.RestoreDump(ctx, cfg, pg.RestoreInput{
						Conn:        conn,
						DBName:      in.DBName,
						DumpPath:    in.DumpPath,
						ConfirmName: in.ConfirmName,
					}, pg.RestoreDeps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "fb-repair":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), firebird.RepairSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				auth := fbAuthFromInputs(cfg, in)
				return runLogged(logsDir, item.ID, now(), r, []string{auth.Password}, func(jr jobReporter) error {
					return firebird.Repair(ctx, cfg, firebird.RepairInput{
						Auth:        auth,
						Database:    in.FBDatabase,
						ConfirmName: in.ConfirmName,
					}, firebird.RepairDeps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	case "fb-sanitize":
		return Job{
			Title: item.Label,
			Steps: append([]string(nil), firebird.SanitizeSteps...),
			Run: func(ctx context.Context, r Reporter) error {
				auth := fbAuthFromInputs(cfg, in)
				return runLogged(logsDir, item.ID, now(), r, []string{auth.Password}, func(jr jobReporter) error {
					return firebird.Sanitize(ctx, cfg, firebird.SanitizeInput{
						Auth:        auth,
						DataDir:     in.FBDataDir,
						DBName:      in.DBName,
						ConfirmName: in.ConfirmName,
					}, firebird.SanitizeDeps{Cmd: deps.Cmd}, jr)
				})
			},
		}
	default:
		return StubJob(item)
	}
}
