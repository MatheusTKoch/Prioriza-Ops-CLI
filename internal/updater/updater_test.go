package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	linuxAsset   = "prioriza-ops-linux-amd64"
	windowsAsset = "prioriza-ops-windows-amd64.exe"
	sampleSHA    = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func TestCheckNewerRemoteRelease(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v0.2.0", "notes for 0.2.0", linuxAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "linux", "amd64", 0)

	got, err := checker.Check(context.Background(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Release.Version != "0.2.0" {
		t.Fatalf("Version = %q, want 0.2.0", got.Release.Version)
	}
	if got.Release.TagName != "v0.2.0" {
		t.Fatalf("TagName = %q, want v0.2.0", got.Release.TagName)
	}
	if got.Release.Notes != "notes for 0.2.0" {
		t.Fatalf("Notes = %q", got.Release.Notes)
	}
	if got.Release.Asset.Name != linuxAsset {
		t.Fatalf("Asset.Name = %q, want %s", got.Release.Asset.Name, linuxAsset)
	}
	if got.Release.Asset.DownloadURL == "" {
		t.Fatal("expected browser_download_url")
	}
	if !got.Newer {
		t.Fatal("expected remote release to be newer")
	}
	if !got.AutoUpdateRequired {
		t.Fatal("expected automatic update to be required")
	}
}

func TestCheckSameVersion(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v0.1.0", "same", linuxAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "linux", "amd64", 0)

	got, err := checker.Check(context.Background(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Newer {
		t.Fatal("same version must not be newer")
	}
	if got.AutoUpdateRequired {
		t.Fatal("same version must not require automatic update")
	}
}

func TestCheckTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	t.Cleanup(srv.Close)

	checker := testChecker(srv, "linux", "amd64", 30*time.Millisecond)
	_, err := checker.Check(context.Background(), "0.1.0")
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "deadline") && !strings.Contains(strings.ToLower(err.Error()), "timeout") {
		t.Fatalf("timeout error = %v", err)
	}
}

func TestCheckNoRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertLatestPath(t, r)
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	checker := testChecker(srv, "linux", "amd64", 0)
	_, err := checker.Check(context.Background(), "0.1.0")
	if !errors.Is(err, ErrNoRelease) {
		t.Fatalf("error = %v, want ErrNoRelease", err)
	}
}

func TestCheckInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertLatestPath(t, r)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{invalid`))
	}))
	t.Cleanup(srv.Close)

	checker := testChecker(srv, "linux", "amd64", 0)
	_, err := checker.Check(context.Background(), "0.1.0")
	if err == nil {
		t.Fatal("expected invalid JSON error")
	}
	if !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("error = %v, want JSON mention", err)
	}
}

func TestCheckMissingPlatformAsset(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v0.2.0", "notes", windowsAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "linux", "amd64", 0)

	_, err := checker.Check(context.Background(), "0.1.0")
	if err == nil {
		t.Fatal("expected missing platform asset error")
	}
	if !strings.Contains(err.Error(), linuxAsset) {
		t.Fatalf("error = %v, want missing %s", err, linuxAsset)
	}
}

func TestParseSHA256Digest(t *testing.T) {
	got, err := ParseSHA256Digest("sha256:" + sampleSHA)
	if err != nil {
		t.Fatal(err)
	}
	if got != sampleSHA {
		t.Fatalf("SHA256 = %q, want %q", got, sampleSHA)
	}

	if _, err := ParseSHA256Digest("md5:" + sampleSHA); err == nil {
		t.Fatal("expected error for non-sha256 digest")
	}
	if _, err := ParseSHA256Digest("sha256:xyz"); err == nil {
		t.Fatal("expected error for short digest")
	}
	if _, err := ParseSHA256Digest("sha256:" + strings.Repeat("g", 64)); err == nil {
		t.Fatal("expected error for non-hex digest")
	}
}

func TestCheckReadsAssetDigest(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v0.2.0", "notes", linuxAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "linux", "amd64", 0)

	got, err := checker.Check(context.Background(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Release.Asset.Digest != "sha256:"+sampleSHA {
		t.Fatalf("Digest = %q", got.Release.Asset.Digest)
	}
	if got.Release.Asset.SHA256 != sampleSHA {
		t.Fatalf("SHA256 = %q, want %q", got.Release.Asset.SHA256, sampleSHA)
	}
}

func TestCheckDevLocalVersionDoesNotRequireAutomaticUpdate(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v9.9.9", "notes", linuxAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "linux", "amd64", 0)

	got, err := checker.Check(context.Background(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	if got.AutoUpdateRequired {
		t.Fatal("dev builds must not require automatic update")
	}
	if got.Newer {
		t.Fatal("dev builds must not be reported as older for automatic update")
	}
	if got.Release.Version != "9.9.9" {
		t.Fatalf("Version = %q, want 9.9.9", got.Release.Version)
	}
}

func TestCheckSelectsWindowsAsset(t *testing.T) {
	srv := newReleaseServer(t, http.StatusOK, sampleRelease("v0.2.0", "notes", windowsAsset, "sha256:"+sampleSHA))
	checker := testChecker(srv, "windows", "amd64", 0)

	got, err := checker.Check(context.Background(), "0.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if got.Release.Asset.Name != windowsAsset {
		t.Fatalf("Asset.Name = %q, want %s", got.Release.Asset.Name, windowsAsset)
	}
}

func TestAssetName(t *testing.T) {
	got, err := AssetName("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if got != linuxAsset {
		t.Fatalf("linux asset = %q", got)
	}
	got, err = AssetName("windows", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if got != windowsAsset {
		t.Fatalf("windows asset = %q", got)
	}
	if _, err := AssetName("darwin", "arm64"); err == nil {
		t.Fatal("expected unsupported platform error")
	}
}

func TestCompareVersions(t *testing.T) {
	cmp, err := CompareVersions("0.1.0", "v0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if cmp >= 0 {
		t.Fatalf("0.1.0 vs 0.2.0 = %d, want < 0", cmp)
	}
	cmp, err = CompareVersions("v1.0.0", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if cmp != 0 {
		t.Fatalf("equal versions = %d, want 0", cmp)
	}
}

func testChecker(srv *httptest.Server, goos, goarch string, timeout time.Duration) *Checker {
	return New(Options{
		HTTPClient: srv.Client(),
		BaseURL:    srv.URL,
		GOOS:       goos,
		GOARCH:     goarch,
		Timeout:    timeout,
	})
}

func newReleaseServer(t *testing.T, status int, payload githubRelease) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertLatestPath(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(payload)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sampleRelease(tag, notes, assetName, digest string) githubRelease {
	return githubRelease{
		TagName: tag,
		Name:    "Prioriza Ops CLI " + tag,
		Body:    notes,
		Assets: []githubAsset{
			{
				Name:               assetName,
				BrowserDownloadURL: "https://example.test/" + assetName,
				Digest:             digest,
			},
		},
	}
}

func assertLatestPath(t *testing.T, r *http.Request) {
	t.Helper()
	want := "/repos/MatheusTKoch/Prioriza-Ops-CLI/releases/latest"
	if r.URL.Path != want {
		t.Fatalf("path = %q, want %q", r.URL.Path, want)
	}
	if r.Method != http.MethodGet {
		t.Fatalf("method = %s, want GET", r.Method)
	}
}
