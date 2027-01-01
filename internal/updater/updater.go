// Package updater checks GitHub Releases for a newer Prioriza Ops CLI build
// and, on startup, can download, verify, and swap the running executable.
package updater

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

// ErrNoRelease is returned when GitHub has no published latest release.
var ErrNoRelease = errors.New("nenhuma release publicada foi encontrada")

const (
	DefaultBaseURL = "https://api.github.com"
	DefaultTimeout = 3 * time.Second
	repoOwner      = "MatheusTKoch"
	repoName       = "Prioriza-Ops-CLI"
	userAgent      = "prioriza-ops-cli"
	maxBodyBytes   = 1 << 20
)

// HTTPDoer is the subset of http.Client used to query GitHub.
type HTTPDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

// Options configures a Checker. Zero values use production defaults.
type Options struct {
	HTTPClient HTTPDoer
	BaseURL    string
	GOOS       string
	GOARCH     string
	Timeout    time.Duration
}

// Checker queries the latest GitHub release for the current platform.
type Checker struct {
	httpClient HTTPDoer
	baseURL    string
	goos       string
	goarch     string
	timeout    time.Duration
}

// Asset is the release file that matches the current platform.
type Asset struct {
	Name        string
	DownloadURL string
	Digest      string
	SHA256      string
}

// Release is the parsed latest GitHub release for this platform.
type Release struct {
	TagName string
	Version string
	Name    string
	Notes   string
	Asset   Asset
}

// Result is the outcome of comparing the local version with the latest release.
type Result struct {
	LocalVersion       string
	Release            Release
	Newer              bool
	AutoUpdateRequired bool
}

type githubRelease struct {
	TagName string        `json:"tag_name"`
	Name    string        `json:"name"`
	Body    string        `json:"body"`
	Assets  []githubAsset `json:"assets"`
}

type githubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
}

// New returns a Checker with injectable HTTP, URL, platform, and timeout.
func New(opts Options) *Checker {
	c := &Checker{
		httpClient: opts.HTTPClient,
		baseURL:    strings.TrimRight(opts.BaseURL, "/"),
		goos:       opts.GOOS,
		goarch:     opts.GOARCH,
		timeout:    opts.Timeout,
	}
	if c.httpClient == nil {
		c.httpClient = &http.Client{}
	}
	if c.baseURL == "" {
		c.baseURL = DefaultBaseURL
	}
	if c.goos == "" {
		c.goos = runtime.GOOS
	}
	if c.goarch == "" {
		c.goarch = runtime.GOARCH
	}
	if c.timeout <= 0 {
		c.timeout = DefaultTimeout
	}
	return c
}

// Check fetches the latest release and compares it with localVersion.
// Builds whose version is "dev" are never marked as requiring an automatic update.
func (c *Checker) Check(ctx context.Context, localVersion string) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	rel, err := c.fetchLatest(ctx)
	if err != nil {
		return nil, err
	}

	result := &Result{
		LocalVersion: localVersion,
		Release:      rel,
	}
	if IsDevVersion(localVersion) {
		return result, nil
	}

	cmp, err := CompareVersions(localVersion, rel.Version)
	if err != nil {
		return nil, err
	}
	result.Newer = cmp < 0
	result.AutoUpdateRequired = result.Newer
	return result, nil
}

func (c *Checker) fetchLatest(ctx context.Context) (Release, error) {
	url := c.baseURL + "/repos/" + repoOwner + "/" + repoName + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, fmt.Errorf("montar consulta da release: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("consultar release mais recente: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return Release{}, fmt.Errorf("ler resposta da release: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return Release{}, ErrNoRelease
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("consultar release mais recente: HTTP %d", resp.StatusCode)
	}

	var payload githubRelease
	if err := json.Unmarshal(body, &payload); err != nil {
		return Release{}, fmt.Errorf("JSON da release inválido: %w", err)
	}

	version := NormalizeVersion(payload.TagName)
	if version == "" {
		return Release{}, fmt.Errorf("release sem tag_name")
	}

	assetName, err := AssetName(c.goos, c.goarch)
	if err != nil {
		return Release{}, err
	}
	asset, err := selectAsset(payload.Assets, assetName)
	if err != nil {
		return Release{}, err
	}

	notes := strings.TrimSpace(payload.Body)
	if notes == "" {
		notes = strings.TrimSpace(payload.Name)
	}

	return Release{
		TagName: payload.TagName,
		Version: version,
		Name:    payload.Name,
		Notes:   notes,
		Asset:   asset,
	}, nil
}

func selectAsset(assets []githubAsset, want string) (Asset, error) {
	for _, asset := range assets {
		if asset.Name != want {
			continue
		}
		sha, err := ParseSHA256Digest(asset.Digest)
		if err != nil {
			return Asset{}, fmt.Errorf("digest do asset %s: %w", want, err)
		}
		if strings.TrimSpace(asset.BrowserDownloadURL) == "" {
			return Asset{}, fmt.Errorf("asset %s sem browser_download_url", want)
		}
		return Asset{
			Name:        asset.Name,
			DownloadURL: asset.BrowserDownloadURL,
			Digest:      asset.Digest,
			SHA256:      sha,
		}, nil
	}
	return Asset{}, fmt.Errorf("asset da plataforma ausente: %s", want)
}

// AssetName returns the GitHub release file name for goos/goarch.
func AssetName(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "prioriza-ops-windows-amd64.exe", nil
	case "linux/amd64":
		return "prioriza-ops-linux-amd64", nil
	default:
		return "", fmt.Errorf("plataforma não suportada: %s/%s", goos, goarch)
	}
}

// ParseSHA256Digest reads a GitHub asset digest in the form sha256:<hex>.
func ParseSHA256Digest(digest string) (string, error) {
	digest = strings.TrimSpace(digest)
	const prefix = "sha256:"
	if !strings.HasPrefix(strings.ToLower(digest), prefix) {
		return "", fmt.Errorf("digest deve estar no formato sha256:<hex>")
	}
	sum := digest[len(prefix):]
	if len(sum) != 64 {
		return "", fmt.Errorf("digest sha256 deve ter 64 caracteres hex")
	}
	if _, err := hex.DecodeString(sum); err != nil {
		return "", fmt.Errorf("digest sha256 inválido: %w", err)
	}
	return strings.ToLower(sum), nil
}

// IsDevVersion reports whether the local build is a development binary.
func IsDevVersion(version string) bool {
	return strings.EqualFold(strings.TrimSpace(version), "dev")
}

// NormalizeVersion strips a leading "v" from a release tag or version string.
func NormalizeVersion(version string) string {
	version = strings.TrimSpace(version)
	return strings.TrimPrefix(version, "v")
}
