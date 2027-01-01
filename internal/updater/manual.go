package updater

import (
	"context"
	"fmt"
)

// ManualResult is the outcome of an explicit "Verificar e Atualizar Agora" action.
type ManualResult struct {
	RefusedDev       bool
	Check            *Result
	AlreadyCurrent   bool
	Updated          bool
	RestartRequested bool
}

// CheckAndApply checks GitHub and, when a newer release exists, applies the same
// download, SHA-256, and .old swap used at startup. Development builds are never replaced.
func CheckAndApply(ctx context.Context, opts StartupOptions) (ManualResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if IsDevVersion(opts.LocalVersion) {
		return ManualResult{RefusedDev: true}, fmt.Errorf("builds de desenvolvimento (dev) não são atualizadas; o binário local não será substituído por uma release")
	}

	report(opts.Progress, "Verificando atualizações...")

	checker := opts.Checker
	if checker == nil {
		checker = New(Options{
			HTTPClient: opts.HTTPClient,
			BaseURL:    opts.BaseURL,
			GOOS:       opts.GOOS,
			GOARCH:     opts.GOARCH,
			Timeout:    opts.CheckTimeout,
		})
	}

	result, err := checker.Check(ctx, opts.LocalVersion)
	if err != nil {
		return ManualResult{}, err
	}
	out := ManualResult{Check: result}
	if result == nil || !result.Newer {
		out.AlreadyCurrent = true
		return out, nil
	}

	exePath, err := resolveExePath(opts)
	if err != nil {
		return out, err
	}
	opts.ExePath = exePath

	report(opts.Progress, "Baixando atualização...")
	if err := ApplyRelease(ctx, result.Release, opts); err != nil {
		return out, err
	}

	report(opts.Progress, "Reiniciando...")
	out.Updated = true
	out.RestartRequested = true
	if opts.Restart != nil {
		if err := opts.Restart(exePath, opts.Args); err != nil {
			return out, err
		}
	}
	return out, nil
}
