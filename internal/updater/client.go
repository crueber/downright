package updater

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

// UpdateInfo summarizes the outcome of an update check.
type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	Available      bool   `json:"available"`
	ManagedInstall bool   `json:"managedInstall"`
	ManagedBy      string `json:"managedBy,omitempty"`
	ReleaseNotes   string `json:"releaseNotes,omitempty"`
	AssetName      string `json:"assetName,omitempty"`
	Verified       bool   `json:"verified"`
	Message        string `json:"message"`
	Error          string `json:"error,omitempty"`
}

// Options configures a Client.
type Options struct {
	Repo           string
	CurrentVersion string
	PublicKeyHex   string
	BaseURL        string
	// extraAllowedHost is an unexported test-only hook for local httptest
	// servers; production callers cannot widen the outbound allow-list.
	extraAllowedHost string
	HTTPTransport    http.RoundTripper
	ExecutablePath   string
	SkipRestart      bool
	OnQuit           func()
}

// Client wraps Wails v3's updater with allow-listed GitHub transport,
// managed-install detection, and sibling .sig Ed25519 verification.
type Client struct {
	mu             sync.Mutex
	currentVersion string
	exePath        string
	pubKey         ed25519.PublicKey
	skipRestart    bool
	updater        *wailsupdater.Updater
	host           *hostBridge
}

// NewClient constructs a configured update Client.
func NewClient(opts Options) (*Client, error) {
	repo := strings.TrimSpace(opts.Repo)
	if repo == "" {
		repo = GitHubRepo
	}
	curVer := strings.TrimSpace(opts.CurrentVersion)
	if curVer == "" {
		curVer = Version
	}
	pubHex := strings.TrimSpace(opts.PublicKeyHex)
	if pubHex == "" {
		pubHex = strings.TrimSpace(UpdatePubKeyHex)
	}

	var pubKey ed25519.PublicKey
	if pubHex != "" {
		raw, err := hex.DecodeString(pubHex)
		if err != nil {
			return nil, fmt.Errorf("updater: invalid public key hex: %w", err)
		}
		if len(raw) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("updater: public key must be %d bytes, got %d", ed25519.PublicKeySize, len(raw))
		}
		pubKey = ed25519.PublicKey(raw)
	}

	exePath := strings.TrimSpace(opts.ExecutablePath)
	if exePath == "" {
		if p, err := os.Executable(); err == nil {
			exePath = p
		}
	}

	allowTransport := &AllowListTransport{
		Base:             opts.HTTPTransport,
		extraAllowedHost: opts.extraAllowedHost,
	}
	captureTransport := &releaseCaptureTransport{base: allowTransport}
	httpClient := &http.Client{
		Timeout:   30 * time.Second,
		Transport: captureTransport,
	}

	ghProv, err := github.New(github.Config{
		Repository:    repo,
		BaseURL:       opts.BaseURL,
		AssetMatcher:  MatchReleaseAsset,
		ChecksumAsset: "SHA256SUMS",
		HTTPClient:    httpClient,
	})
	if err != nil {
		return nil, err
	}

	signedProv := &signedGitHubProvider{
		gh:         ghProv,
		httpClient: httpClient,
		capture:    captureTransport,
	}

	host := &hostBridge{onQuit: opts.OnQuit}
	u := wailsupdater.New(host)
	err = u.Init(wailsupdater.Config{
		CurrentVersion: curVer,
		Providers:      []wailsupdater.Provider{signedProv},
		PublicKey:      pubKey,
		Window:         wailsupdater.WindowNone,
	})
	if err != nil {
		return nil, err
	}

	return &Client{
		currentVersion: curVer,
		exePath:        exePath,
		pubKey:         pubKey,
		skipRestart:    opts.SkipRestart,
		updater:        u,
		host:           host,
	}, nil
}

// Check queries GitHub Releases for a newer version without downloading or
// installing the artifact.
func (c *Client) Check(ctx context.Context) (UpdateInfo, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if managed, by := DetectManagedInstall(c.exePath); managed {
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			LatestVersion:  c.currentVersion,
			Available:      false,
			ManagedInstall: true,
			ManagedBy:      by,
			Message:        fmt.Sprintf("Downright is managed by %s. Please update using %s.", by, by),
		}, nil
	}

	if len(c.pubKey) == 0 {
		msg := "Update checks require a built-in Ed25519 signing public key; refusing unverified update metadata."
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			Available:      false,
			Verified:       false,
			Message:        msg,
			Error:          msg,
		}, nil
	}

	rel, err := c.updater.Check(ctx)
	if err != nil {
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			Available:      false,
			Verified:       false,
			Message:        err.Error(),
			Error:          err.Error(),
		}, err
	}
	if rel == nil {
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			LatestVersion:  c.currentVersion,
			Available:      false,
			Message:        "Downright is up to date.",
		}, nil
	}

	if rel.Verification == nil || len(rel.Verification.Digest) == 0 || len(rel.Verification.Signature) == 0 {
		msg := fmt.Sprintf("Update %s is missing Ed25519 signature metadata; refusing to offer an unverified update.", rel.Version)
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			LatestVersion:  rel.Version,
			Available:      false,
			Verified:       false,
			Message:        msg,
			Error:          msg,
		}, nil
	}

	if !ed25519.Verify(c.pubKey, rel.Verification.Digest, rel.Verification.Signature) {
		msg := fmt.Sprintf("Update %s failed Ed25519 signature verification; refusing to offer an unverified update.", rel.Version)
		return UpdateInfo{
			CurrentVersion: c.currentVersion,
			LatestVersion:  rel.Version,
			Available:      false,
			Verified:       false,
			Message:        msg,
			Error:          msg,
		}, nil
	}

	return UpdateInfo{
		CurrentVersion: c.currentVersion,
		LatestVersion:  rel.Version,
		Available:      true,
		ReleaseNotes:   rel.Notes,
		AssetName:      rel.Artifact.Filename,
		Verified:       true,
		Message:        fmt.Sprintf("Update %s is available and verified (Ed25519 + SHA-256).", rel.Version),
	}, nil
}

// Apply downloads, verifies (SHA-256 + Ed25519 fail-closed when PublicKey is
// configured), and stages/applies the pending update.
func (c *Client) Apply(ctx context.Context, onProgress func(written, total int64)) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if managed, by := DetectManagedInstall(c.exePath); managed {
		return fmt.Errorf("updater: self-update is disabled for %s installations", by)
	}
	if len(c.pubKey) == 0 {
		return errors.New("updater: refusing to apply an update without a configured Ed25519 public key")
	}

	c.host.setProgressCallback(onProgress)
	defer c.host.setProgressCallback(nil)

	state := c.updater.State()
	if state != wailsupdater.StateAvailable && state != wailsupdater.StateReady {
		rel, err := c.updater.Check(ctx)
		if err != nil {
			return err
		}
		if rel == nil {
			return errors.New("updater: already up to date")
		}
	}

	if err := c.updater.DownloadAndInstall(ctx); err != nil {
		return err
	}
	if !c.skipRestart {
		return c.updater.Restart(ctx)
	}
	return nil
}

// DownloadedPath returns the staged update path after a successful Apply.
func (c *Client) DownloadedPath() string {
	return c.updater.DownloadedPath()
}

// SetOnQuit configures the quit callback invoked when Restart prepares an in-place swap.
func (c *Client) SetOnQuit(fn func()) {
	c.host.setOnQuit(fn)
}

// MatchReleaseAsset selects the self-updatable single-entry archive for the running platform:
// .zip on macOS and Windows (skipping .dmg and -setup.exe installers) and .tar.gz on Linux
// (skipping .deb, .rpm, .pkg.tar.zst, -desktop-installer.tar.gz, -desktop.tar.gz, and
// -appdir.tar.gz). Falls back to github.DefaultAssetMatcher when no archive extension matches
// (e.g. test fixtures).
func MatchReleaseAsset(req wailsupdater.CheckRequest, assets []github.ReleaseAsset) int {
	plat := strings.ToLower(strings.TrimSpace(req.Platform))
	arch := strings.ToLower(strings.TrimSpace(req.Arch))

	for i, a := range assets {
		name := strings.ToLower(a.Name)
		if isSkippedInstallerOrSidecar(name) {
			continue
		}
		if plat != "" && !strings.Contains(name, plat) {
			continue
		}
		if arch != "" && !matchesArch(name, arch) {
			continue
		}
		switch plat {
		case "darwin", "windows":
			if strings.HasSuffix(name, ".zip") {
				return i
			}
		case "linux":
			if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") {
				return i
			}
		default:
			if strings.HasSuffix(name, ".zip") || strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tgz") {
				return i
			}
		}
	}
	return github.DefaultAssetMatcher(req, assets)
}

func isSkippedInstallerOrSidecar(lower string) bool {
	for _, suf := range []string{
		".sig", ".asc", ".dmg", ".deb", ".rpm", ".pkg.tar.zst",
		"-setup.exe", "-appdir.tar.gz", "-desktop.tar.gz",
		".sha256", ".sha512", ".sums", ".checksum", ".checksums",
	} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	if strings.Contains(lower, "-installer.") || strings.Contains(lower, "_installer.") || lower == "installer.exe" {
		return true
	}
	for _, tok := range []string{"checksums", "sha256sums", "sha512sums"} {
		if lower == tok || strings.HasPrefix(lower, tok+".") {
			return true
		}
	}
	return false
}

func matchesArch(name, arch string) bool {
	if strings.Contains(name, arch) {
		return true
	}
	if arch == "amd64" && (strings.Contains(name, "x86_64") || strings.Contains(name, "x64")) {
		return true
	}
	if arch == "arm64" && strings.Contains(name, "aarch64") {
		return true
	}
	return false
}

// signedGitHubProvider wraps Wails' github.Provider to additionally fetch the
// sibling <asset>.sig Ed25519 signature over the 32-byte SHA-256 digest.
type signedGitHubProvider struct {
	gh         *github.Provider
	httpClient *http.Client
	capture    *releaseCaptureTransport
}

func (p *signedGitHubProvider) Name() string {
	return p.gh.Name()
}

func (p *signedGitHubProvider) Check(ctx context.Context, req wailsupdater.CheckRequest) (*wailsupdater.Release, error) {
	p.capture.clear()
	rel, err := p.gh.Check(ctx, req)
	if err != nil || rel == nil {
		return rel, err
	}

	sigAssetName := rel.Artifact.Filename + ".sig"
	sigURL, ok := p.capture.assetURL(sigAssetName)
	if !ok || sigURL == "" {
		return rel, nil
	}

	sigBytes, err := p.fetchSignature(ctx, sigURL)
	if err != nil {
		return nil, err
	}
	if len(sigBytes) == 0 {
		return rel, nil
	}

	if rel.Verification == nil {
		rel.Verification = &wailsupdater.Verification{}
	}
	rel.Verification.SignatureAlgo = "ed25519"
	rel.Verification.Signature = sigBytes
	return rel, nil
}

func (p *signedGitHubProvider) Download(ctx context.Context, r *wailsupdater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	return p.gh.Download(ctx, r, dst, onProgress)
}

func (p *signedGitHubProvider) fetchSignature(ctx context.Context, sigURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sigURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("updater: fetch signature sidecar: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("updater: signature sidecar HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return nil, fmt.Errorf("updater: read signature sidecar: %w", err)
	}

	trimmed := strings.TrimSpace(string(body))
	sigBytes, err := hex.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("updater: decode hex signature sidecar: %w", err)
	}
	if len(sigBytes) != ed25519.SignatureSize {
		return nil, fmt.Errorf("updater: signature sidecar has length %d, want %d", len(sigBytes), ed25519.SignatureSize)
	}
	return sigBytes, nil
}

// releaseCaptureTransport records asset URLs from GitHub Releases API responses
// so the wrapper can locate <asset>.sig without an extra API round-trip.
type releaseCaptureTransport struct {
	base http.RoundTripper

	mu     sync.RWMutex
	assets map[string]string
}

func (t *releaseCaptureTransport) clear() {
	t.mu.Lock()
	t.assets = nil
	t.mu.Unlock()
}

func (t *releaseCaptureTransport) assetURL(name string) (string, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.assets == nil {
		return "", false
	}
	u, ok := t.assets[name]
	return u, ok
}

func (t *releaseCaptureTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil || resp == nil {
		return resp, err
	}
	if resp.StatusCode == http.StatusOK && req.Method == http.MethodGet &&
		strings.Contains(req.URL.Path, "/releases") &&
		!strings.Contains(req.URL.Path, "/releases/assets/") {
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(body))
		if rerr == nil {
			t.captureAssets(body)
		}
	}
	return resp, nil
}

func (t *releaseCaptureTransport) captureAssets(body []byte) {
	type assetJSON struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	}
	type releaseJSON struct {
		Draft  bool        `json:"draft"`
		Assets []assetJSON `json:"assets"`
	}

	var rel releaseJSON
	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, []byte("[")) {
		var list []releaseJSON
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return
		}
		found := false
		for _, item := range list {
			if !item.Draft {
				rel = item
				found = true
				break
			}
		}
		if !found {
			return
		}
	} else {
		if err := json.Unmarshal(trimmed, &rel); err != nil {
			return
		}
	}

	m := make(map[string]string, len(rel.Assets))
	for _, a := range rel.Assets {
		if a.Name != "" && a.URL != "" {
			m[a.Name] = a.URL
		}
	}
	t.mu.Lock()
	t.assets = m
	t.mu.Unlock()
}

type hostBridge struct {
	mu         sync.Mutex
	onProgress func(written, total int64)
	onQuit     func()
}

func (h *hostBridge) setOnQuit(fn func()) {
	h.mu.Lock()
	h.onQuit = fn
	h.mu.Unlock()
}

func (h *hostBridge) setProgressCallback(cb func(written, total int64)) {
	h.mu.Lock()
	h.onProgress = cb
	h.mu.Unlock()
}

func (h *hostBridge) Emit(name string, data ...any) bool {
	if name == wailsupdater.EventDownloadProgress && len(data) > 0 {
		if p, ok := data[0].(wailsupdater.Progress); ok {
			h.mu.Lock()
			cb := h.onProgress
			h.mu.Unlock()
			if cb != nil {
				cb(p.Written, p.Total)
			}
		}
	}
	return true
}

func (h *hostBridge) OnEvent(string, func(any)) func() {
	return func() {}
}

func (h *hostBridge) OpenWindow(wailsupdater.WindowOptions) wailsupdater.WindowHandle {
	return noopWindow{}
}

func (h *hostBridge) Quit() {
	h.mu.Lock()
	fn := h.onQuit
	h.mu.Unlock()
	if fn != nil {
		fn()
	}
}

type noopWindow struct{}

func (noopWindow) EmitEvent(string, ...any) bool { return false }
func (noopWindow) Show()                         {}
func (noopWindow) Close()                        {}
