package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMaybeAutoUpdateNewerReleaseSwapsAndRequestsRestart(t *testing.T) {
	payload := []byte("new-linux-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.2.0")

	var restartedExe string
	var restartedArgs []string
	got := MaybeAutoUpdate(context.Background(), env.options("0.1.0", func(exe string, args []string) error {
		restartedExe = exe
		restartedArgs = append([]string{}, args...)
		return nil
	}))

	if !got.Updated || !got.RestartRequested {
		t.Fatalf("result = %+v, want updated restart", got)
	}
	if got.ContinuedWithoutUpdate {
		t.Fatal("successful update must not continue on the old version")
	}
	assertFileContent(t, env.exePath, payload)
	assertFileContent(t, env.exePath+".old", []byte("old-binary"))
	if _, err := os.Stat(env.exePath + ".new"); !os.IsNotExist(err) {
		t.Fatal("temp download must be moved to the official executable name")
	}
	if restartedExe != env.exePath {
		t.Fatalf("restart exe = %q, want %q", restartedExe, env.exePath)
	}
	if len(restartedArgs) != 2 || restartedArgs[1] != "--flag" {
		t.Fatalf("restart args = %v", restartedArgs)
	}
}

func TestMaybeAutoUpdateHashMismatchDoesNotSwap(t *testing.T) {
	payload := []byte("tampered-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sampleSHA, "v0.2.0")

	restarted := false
	got := MaybeAutoUpdate(context.Background(), env.options("0.1.0", func(string, []string) error {
		restarted = true
		return nil
	}))

	if got.Updated || got.RestartRequested || restarted {
		t.Fatalf("hash mismatch must not update or restart: %+v", got)
	}
	if !got.ContinuedWithoutUpdate {
		t.Fatal("hash mismatch must continue on the current version")
	}
	assertFileContent(t, env.exePath, []byte("old-binary"))
	if _, err := os.Stat(env.exePath + ".old"); !os.IsNotExist(err) {
		t.Fatal("hash mismatch must not create .old")
	}
	if _, err := os.Stat(env.exePath + ".new"); !os.IsNotExist(err) {
		t.Fatal("hash mismatch must delete the temp download")
	}
}

func TestMaybeAutoUpdateTimeoutContinuesWithoutUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := MaybeAutoUpdate(context.Background(), StartupOptions{
		LocalVersion: "0.1.0",
		Checker: New(Options{
			HTTPClient: srv.Client(),
			BaseURL:    srv.URL,
			GOOS:       "linux",
			GOARCH:     "amd64",
			Timeout:    30 * time.Millisecond,
		}),
		HTTPClient:      srv.Client(),
		FS:              OSFS{},
		GOOS:            "linux",
		GOARCH:          "amd64",
		ExePath:         exePath,
		DownloadTimeout: time.Second,
		Restart: func(string, []string) error {
			t.Fatal("timeout must not restart")
			return nil
		},
	})
	if !got.ContinuedWithoutUpdate || got.Updated || got.RestartRequested {
		t.Fatalf("timeout result = %+v", got)
	}
	assertFileContent(t, exePath, []byte("old-binary"))
}

func TestMaybeAutoUpdateDevSkipsUpdate(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	got := MaybeAutoUpdate(context.Background(), StartupOptions{
		LocalVersion: "dev",
		Checker: New(Options{
			HTTPClient: srv.Client(),
			BaseURL:    srv.URL,
			GOOS:       "linux",
			GOARCH:     "amd64",
		}),
		HTTPClient: srv.Client(),
		Restart: func(string, []string) error {
			t.Fatal("dev builds must not restart")
			return nil
		},
	})
	if !got.SkippedDev || !got.ContinuedWithoutUpdate {
		t.Fatalf("dev result = %+v", got)
	}
	if hit {
		t.Fatal("dev builds must skip the GitHub check")
	}
}

func TestRemoveLeftoverOldOnSuccessfulNextStart(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	oldPath := exePath + ".old"
	if err := os.WriteFile(exePath, []byte("new-binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldPath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := RemoveLeftoverOld(OSFS{}, exePath); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("leftover .old must be removed on the next successful start")
	}
	assertFileContent(t, exePath, []byte("new-binary"))
}

func TestMaybeAutoUpdateDoesNotTouchConfigOrLogs(t *testing.T) {
	payload := []byte("new-linux-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.2.0")

	leftoverConfig := filepath.Join(env.dir, "config.yaml")
	leftoverLogs := filepath.Join(env.dir, "logs")
	leftoverLogPath := filepath.Join(leftoverLogs, "run.log")
	userDir := t.TempDir()
	userConfig := filepath.Join(userDir, "config.yaml")
	userLogs := filepath.Join(userDir, "prioriza_ops_log")
	userLogPath := filepath.Join(userLogs, "run.log")
	if err := os.WriteFile(leftoverConfig, []byte("keep-old-config"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(leftoverLogs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(leftoverLogPath, []byte("keep-old-log"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userConfig, []byte("keep-user-config"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(userLogs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userLogPath, []byte("keep-user-log"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := MaybeAutoUpdate(context.Background(), env.options("0.1.0", func(string, []string) error {
		return nil
	}))
	if !got.Updated {
		t.Fatalf("expected update, got %+v", got)
	}
	assertFileContent(t, leftoverConfig, []byte("keep-old-config"))
	assertFileContent(t, leftoverLogPath, []byte("keep-old-log"))
	assertFileContent(t, userConfig, []byte("keep-user-config"))
	assertFileContent(t, userLogPath, []byte("keep-user-log"))
}

func TestMaybeAutoUpdateWindowsRenamePath(t *testing.T) {
	payload := []byte("new-windows-binary")
	env := newUpdateEnv(t, "windows", "prioriza-ops.exe", payload, sha256Hex(payload), "v0.2.0")
	rec := &recordingFS{FS: OSFS{}}

	opts := env.options("0.1.0", func(string, []string) error { return nil })
	opts.FS = rec
	opts.GOOS = "windows"

	got := MaybeAutoUpdate(context.Background(), opts)
	if !got.Updated || !got.RestartRequested {
		t.Fatalf("windows update result = %+v", got)
	}

	wantOld := env.exePath + ".old"
	wantNew := env.exePath + ".new"
	if !rec.renamed(env.exePath, wantOld) {
		t.Fatalf("windows swap must rename the running exe to .old, renames=%v", rec.renames)
	}
	if !rec.renamed(wantNew, env.exePath) {
		t.Fatalf("windows swap must move the temp file onto the official name, renames=%v", rec.renames)
	}
	if rec.overwroteInPlace(env.exePath) {
		t.Fatal("windows swap must not overwrite the running exe in place")
	}
	assertFileContent(t, env.exePath, payload)
	assertFileContent(t, wantOld, []byte("old-binary"))
}

func TestDownloadTimeoutIsSeparateFromMetadataTimeout(t *testing.T) {
	if DefaultTimeout != 3*time.Second {
		t.Fatalf("metadata timeout = %s, want 3s", DefaultTimeout)
	}
	if DefaultDownloadTimeout <= DefaultTimeout {
		t.Fatalf("download timeout %s must be longer than metadata timeout %s", DefaultDownloadTimeout, DefaultTimeout)
	}
}

type updateEnv struct {
	dir     string
	exePath string
	server  *httptest.Server
	goos    string
}

func newUpdateEnv(t *testing.T, goos, exeName string, payload []byte, digestSHA, tag string) updateEnv {
	t.Helper()
	dir := t.TempDir()
	exePath := filepath.Join(dir, exeName)
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	assetName, err := AssetName(goos, "amd64")
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/MatheusTKoch/Prioriza-Ops-CLI/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		assertLatestPath(t, r)
		rel := sampleRelease(tag, "notes", assetName, "sha256:"+digestSHA)
		rel.Assets[0].BrowserDownloadURL = srv.URL + "/download"
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/download", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return updateEnv{dir: dir, exePath: exePath, server: srv, goos: goos}
}

func (e updateEnv) options(localVersion string, restart RestartFunc) StartupOptions {
	return StartupOptions{
		LocalVersion: localVersion,
		Checker: New(Options{
			HTTPClient: e.server.Client(),
			BaseURL:    e.server.URL,
			GOOS:       e.goos,
			GOARCH:     "amd64",
			Timeout:    time.Second,
		}),
		HTTPClient:      e.server.Client(),
		FS:              OSFS{},
		GOOS:            e.goos,
		GOARCH:          "amd64",
		ExePath:         e.exePath,
		Args:            []string{e.exePath, "--flag"},
		DownloadTimeout: 2 * time.Second,
		Restart:         restart,
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func assertFileContent(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s = %q, want %q", path, got, want)
	}
}

type recordingFS struct {
	FS
	mu      sync.Mutex
	renames [][2]string
	opens   []string
}

func (r *recordingFS) Rename(oldpath, newpath string) error {
	r.mu.Lock()
	r.renames = append(r.renames, [2]string{oldpath, newpath})
	r.mu.Unlock()
	return r.FS.Rename(oldpath, newpath)
}

func (r *recordingFS) OpenFile(name string, flag int, perm os.FileMode) (File, error) {
	r.mu.Lock()
	r.opens = append(r.opens, name)
	r.mu.Unlock()
	return r.FS.OpenFile(name, flag, perm)
}

func (r *recordingFS) renamed(oldpath, newpath string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, pair := range r.renames {
		if pair[0] == oldpath && pair[1] == newpath {
			return true
		}
	}
	return false
}

func (r *recordingFS) overwroteInPlace(exePath string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, name := range r.opens {
		if name == exePath {
			return true
		}
	}
	return false
}

func TestMaybeAutoUpdateOfflineContinuesWithoutUpdate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	client := srv.Client()
	baseURL := srv.URL
	srv.Close()

	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := MaybeAutoUpdate(context.Background(), StartupOptions{
		LocalVersion: "0.1.0",
		Checker: New(Options{
			HTTPClient: client,
			BaseURL:    baseURL,
			GOOS:       "linux",
			GOARCH:     "amd64",
			Timeout:    time.Second,
		}),
		HTTPClient: client,
		FS:         OSFS{},
		ExePath:    exePath,
		Restart: func(string, []string) error {
			t.Fatal("offline check must not restart")
			return nil
		},
	})
	if !got.ContinuedWithoutUpdate || got.Updated || got.RestartRequested {
		t.Fatalf("offline result = %+v", got)
	}
	assertFileContent(t, exePath, []byte("old-binary"))
}

func TestRestartEnvClearsElevationMarker(t *testing.T) {
	got := environWithoutElevationMarker([]string{
		"PATH=/bin",
		"PRIORIZA_OPS_ELEVATION_ATTEMPTED=1",
		"HOME=/tmp",
	})
	if len(got) != 2 || got[0] != "PATH=/bin" || got[1] != "HOME=/tmp" {
		t.Fatalf("restart env = %v, want marker removed so main() can elevate again", got)
	}
}

func TestRestartArgvKeepsOriginalFlags(t *testing.T) {
	got := restartArgv("/opt/prioriza-ops", []string{"prioriza-ops", "--flag", "valor"})
	if len(got) != 3 || got[0] != "/opt/prioriza-ops" || got[1] != "--flag" || got[2] != "valor" {
		t.Fatalf("restart argv = %v", got)
	}
	if args := restartCommandArgs([]string{"prioriza-ops"}); len(args) != 0 {
		t.Fatalf("command args = %v, want none", args)
	}
}

func TestMaybeAutoUpdateRecordsCheckError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	client := srv.Client()
	baseURL := srv.URL
	srv.Close()

	dir := t.TempDir()
	exePath := filepath.Join(dir, "prioriza-ops")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	got := MaybeAutoUpdate(context.Background(), StartupOptions{
		LocalVersion: "0.1.0",
		Checker: New(Options{
			HTTPClient: client,
			BaseURL:    baseURL,
			GOOS:       "linux",
			GOARCH:     "amd64",
			Timeout:    time.Second,
		}),
		HTTPClient: client,
		FS:         OSFS{},
		ExePath:    exePath,
	})
	if got.Err == nil {
		t.Fatal("offline check must keep the error for logging")
	}
	if !got.ContinuedWithoutUpdate || got.Updated || got.Cancelled {
		t.Fatalf("offline result = %+v", got)
	}
}

func TestMaybeAutoUpdateRecordsHashMismatch(t *testing.T) {
	payload := []byte("tampered-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sampleSHA, "v0.2.0")

	got := MaybeAutoUpdate(context.Background(), env.options("0.1.0", nil))
	if got.Err == nil || !strings.Contains(got.Err.Error(), "SHA-256") {
		t.Fatalf("hash mismatch error = %v", got.Err)
	}
	if got.Updated || !got.ContinuedWithoutUpdate {
		t.Fatalf("hash mismatch result = %+v", got)
	}
}

func TestMaybeAutoUpdateCancelBeforeSwapKeepsCurrentBinary(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	payload := []byte("new-linux-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.2.0")
	env.server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/download") {
			close(started)
			select {
			case <-r.Context().Done():
				return
			case <-release:
			}
		}
		if strings.Contains(r.URL.Path, "/releases/latest") {
			assetName, err := AssetName("linux", "amd64")
			if err != nil {
				t.Errorf("asset name: %v", err)
				return
			}
			rel := sampleRelease("v0.2.0", "notes", assetName, "sha256:"+sha256Hex(payload))
			rel.Assets[0].BrowserDownloadURL = env.server.URL + "/download"
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(rel)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan StartupResult, 1)
	go func() {
		done <- MaybeAutoUpdate(ctx, env.options("0.1.0", func(string, []string) error {
			t.Error("cancelled update must not restart")
			return nil
		}))
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("download did not start")
	}
	cancel()

	var got StartupResult
	select {
	case got = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled update did not return")
	}
	close(release)

	if !got.Cancelled || !got.ContinuedWithoutUpdate || got.Updated {
		t.Fatalf("cancel result = %+v", got)
	}
	if got.Err == nil {
		t.Fatal("cancelled update must keep the error")
	}
	assertFileContent(t, env.exePath, []byte("old-binary"))
}

func TestMaybeAutoUpdateCancelAfterSwapStillUpdates(t *testing.T) {
	payload := []byte("new-linux-binary")
	env := newUpdateEnv(t, "linux", "prioriza-ops", payload, sha256Hex(payload), "v0.2.0")
	started := make(chan struct{})
	release := make(chan struct{})
	fs := &blockFirstRenameFS{FS: OSFS{}, started: started, release: release}

	ctx, cancel := context.WithCancel(context.Background())
	opts := env.options("0.1.0", nil)
	opts.FS = fs

	done := make(chan StartupResult, 1)
	go func() {
		done <- MaybeAutoUpdate(ctx, opts)
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("swap did not start")
	}
	cancel()
	close(release)

	var got StartupResult
	select {
	case got = <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("swap did not finish after cancel")
	}
	if !got.Updated || !got.RestartRequested || got.Cancelled {
		t.Fatalf("swap already started must finish: %+v", got)
	}
	assertFileContent(t, env.exePath, payload)
}

type blockFirstRenameFS struct {
	FS
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (b *blockFirstRenameFS) Rename(oldpath, newpath string) error {
	b.once.Do(func() {
		close(b.started)
		<-b.release
	})
	return b.FS.Rename(oldpath, newpath)
}
