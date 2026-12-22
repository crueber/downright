package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"

	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestAllowListTransport(t *testing.T) {
	okServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer okServer.Close()

	extraHost := strings.TrimPrefix(okServer.URL, "https://")
	tr := &AllowListTransport{
		Base:             okServer.Client().Transport,
		extraAllowedHost: extraHost,
	}
	client := &http.Client{Transport: tr}

	// Allowed test host over HTTPS succeeds.
	resp, err := client.Get(okServer.URL + "/ok")
	if err != nil {
		t.Fatalf("expected allowed TLS host to succeed, got %v", err)
	}
	_ = resp.Body.Close()

	// HTTP (non-TLS) must always be rejected, even for allow-listed hosts.
	if _, err := client.Get("http://api.github.com/repos/crueber/downright/releases/latest"); err == nil {
		t.Fatal("expected http://api.github.com to be rejected")
	}

	// Disallowed outbound HTTPS host must be rejected without touching the network.
	for _, bad := range []string{
		"https://evil.example.com/payload",
		"https://api.github.com.evil.com/payload",
		"https://raw.githubusercontent.com/crueber/downright/main/README.md",
	} {
		if _, err := client.Get(bad); err == nil {
			t.Fatalf("expected disallowed host %s to be rejected", bad)
		}
	}
}

func TestDetectManagedInstall(t *testing.T) {
	cases := []struct {
		path    string
		managed bool
		by      string
	}{
		{"/opt/homebrew/Cellar/downright/0.1.0/bin/downright", true, "Homebrew"},
		{"/opt/homebrew/bin/downright", true, "Homebrew"},
		{"/usr/local/Cellar/downright/0.1.0/bin/downright", true, "Homebrew"},
		{"/snap/downright/current/bin/downright", true, "Snap"},
		{"/app/bin/downright", true, "Flatpak"},
		{"/usr/bin/downright", true, "system package"},
		{"/Applications/Downright.app/Contents/MacOS/Downright", false, ""},
		{"/Users/alice/bin/downright", false, ""},
	}
	for _, tc := range cases {
		m, by := DetectManagedInstall(tc.path)
		if m != tc.managed || by != tc.by {
			t.Errorf("DetectManagedInstall(%q) = (%v, %q), want (%v, %q)", tc.path, m, by, tc.managed, tc.by)
		}
	}
}

func TestClientSignedUpdateVerification(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubHex := hex.EncodeToString(pub)

	assetName := fmt.Sprintf("downright-%s-%s.bin", runtime.GOOS, runtime.GOARCH)
	validPayload := []byte("downright-release-binary-v0.2.0")
	sum := sha256.Sum256(validPayload)
	sig := ed25519.Sign(priv, sum[:])

	t.Run("valid Ed25519 and SHA-256 succeeds", func(t *testing.T) {
		srv := newMockReleaseServer(t, releaseFixture{
			tag:          "v0.2.0",
			assetName:    assetName,
			assetBody:    validPayload,
			checksumsTxt: fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName),
			sigHex:       hex.EncodeToString(sig),
			includeSig:   true,
		})
		defer srv.Close()

		c := newTestClient(t, srv, pubHex, "/Applications/Downright.app/Contents/MacOS/Downright")
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if !info.Available || info.LatestVersion != "0.2.0" || !info.Verified {
			t.Fatalf("unexpected UpdateInfo: %+v", info)
		}

		var gotProgress bool
		if err := c.Apply(context.Background(), func(written, total int64) {
			if written > 0 {
				gotProgress = true
			}
		}); err != nil {
			t.Fatalf("Apply failed: %v", err)
		}
		if !gotProgress {
			t.Fatal("expected progress callback during Apply")
		}
		if staged := c.DownloadedPath(); staged != "" {
			_ = os.RemoveAll(staged)
		}
	})

	t.Run("tampered asset fails closed", func(t *testing.T) {
		srv := newMockReleaseServer(t, releaseFixture{
			tag:          "v0.2.0",
			assetName:    assetName,
			assetBody:    []byte("tampered-binary-payload"),
			checksumsTxt: fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName),
			sigHex:       hex.EncodeToString(sig),
			includeSig:   true,
		})
		defer srv.Close()

		c := newTestClient(t, srv, pubHex, "/Applications/Downright.app/Contents/MacOS/Downright")
		if _, err := c.Check(context.Background()); err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if err := c.Apply(context.Background(), nil); err == nil {
			t.Fatal("expected Apply to fail on tampered asset, got nil")
		}
	})

	t.Run("missing or stripped signature fails closed when PublicKey is set", func(t *testing.T) {
		srv := newMockReleaseServer(t, releaseFixture{
			tag:          "v0.2.0",
			assetName:    assetName,
			assetBody:    validPayload,
			checksumsTxt: fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName),
			includeSig:   false,
		})
		defer srv.Close()

		c := newTestClient(t, srv, pubHex, "/Applications/Downright.app/Contents/MacOS/Downright")
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if info.Available || info.Verified || info.Error == "" {
			t.Fatalf("expected Available=false, Verified=false, and explicit error when .sig is stripped: %+v", info)
		}
		if err := c.Apply(context.Background(), nil); err == nil {
			t.Fatal("expected Apply to fail closed when PublicKey is set and .sig is stripped")
		}
	})

	t.Run("invalid Ed25519 signature fails closed and is not offered", func(t *testing.T) {
		badSig := make([]byte, ed25519.SignatureSize)
		srv := newMockReleaseServer(t, releaseFixture{
			tag:          "v0.2.0",
			assetName:    assetName,
			assetBody:    validPayload,
			checksumsTxt: fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName),
			sigHex:       hex.EncodeToString(badSig),
			includeSig:   true,
		})
		defer srv.Close()

		c := newTestClient(t, srv, pubHex, "/Applications/Downright.app/Contents/MacOS/Downright")
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("Check failed: %v", err)
		}
		if info.Available || info.Verified || info.Error == "" {
			t.Fatalf("expected unverified update to be unavailable with explicit error: %+v", info)
		}
		if err := c.Apply(context.Background(), nil); err == nil {
			t.Fatal("expected Apply to fail closed on invalid signature")
		}
	})

	t.Run("malformed signature sidecar fails check", func(t *testing.T) {
		srv := newMockReleaseServer(t, releaseFixture{
			tag:          "v0.2.0",
			assetName:    assetName,
			assetBody:    validPayload,
			checksumsTxt: fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName),
			sigHex:       "not-valid-hex-or-length",
			includeSig:   true,
		})
		defer srv.Close()

		c := newTestClient(t, srv, pubHex, "/Applications/Downright.app/Contents/MacOS/Downright")
		info, err := c.Check(context.Background())
		if err == nil {
			t.Fatal("expected Check to error on malformed signature sidecar")
		}
		if info.Available || info.Verified {
			t.Fatalf("expected malformed signature not to be offered: %+v", info)
		}
	})

	t.Run("managed install refuses Apply", func(t *testing.T) {
		c, err := NewClient(Options{
			CurrentVersion: "0.1.0-dev",
			PublicKeyHex:   pubHex,
			ExecutablePath: "/opt/homebrew/Cellar/downright/0.1.0/bin/downright",
			SkipRestart:    true,
		})
		if err != nil {
			t.Fatal(err)
		}
		info, err := c.Check(context.Background())
		if err != nil {
			t.Fatalf("Check on managed install failed: %v", err)
		}
		if !info.ManagedInstall || info.ManagedBy != "Homebrew" {
			t.Fatalf("expected ManagedInstall=true/Homebrew, got %+v", info)
		}
		if err := c.Apply(context.Background(), nil); err == nil {
			t.Fatal("expected Apply to refuse managed installation")
		}
	})
}

func TestClientPublicKeyConfigurationFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name string
		key  string
	}{
		{name: "empty key", key: ""},
		{name: "non-hex key", key: "zzzz"},
		{name: "short key", key: "abcd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewClient(Options{
				CurrentVersion: "0.1.0-dev",
				PublicKeyHex:   tc.key,
				SkipRestart:    true,
			})
			if tc.key == "" {
				if err != nil {
					t.Fatalf("empty key should construct a fail-closed client, got error: %v", err)
				}
				// Avoid relying on UpdatePubKeyHex build-time ldflags.
				c, err := NewClient(Options{
					CurrentVersion: "0.1.0-dev",
					PublicKeyHex:   " ",
					SkipRestart:    true,
				})
				if err != nil {
					t.Fatalf("NewClient blank key failed: %v", err)
				}
				if len(c.pubKey) != 0 {
					t.Fatal("expected no public key to be configured")
				}
				info, err := c.Check(context.Background())
				if err != nil {
					t.Fatalf("Check should return an explicit failure state, not an error: %v", err)
				}
				if info.Available || info.Verified || info.Error == "" {
					t.Fatalf("expected fail-closed Check result without key: %+v", info)
				}
				if err := c.Apply(context.Background(), nil); err == nil {
					t.Fatal("expected Apply to fail closed without a public key")
				}
				return
			}
			if err == nil {
				t.Fatalf("expected NewClient to reject malformed public key %q", tc.key)
			}
		})
	}
}

func TestMatchReleaseAssetAllPlatforms(t *testing.T) {
	names := []string{
		"Downright-0.1.3-darwin-amd64-app.zip",
		"Downright-0.1.3-darwin-amd64-app.zip.sig",
		"Downright-0.1.3-darwin-amd64.dmg",
		"Downright-0.1.3-darwin-arm64-app.zip",
		"Downright-0.1.3-darwin-arm64.dmg",
		"Downright-0.1.3-linux-amd64-appdir.tar.gz",
		"Downright-0.1.3-linux-amd64-desktop-installer.tar.gz",
		"Downright-0.1.3-linux-amd64.deb",
		"Downright-0.1.3-linux-amd64.pkg.tar.zst",
		"Downright-0.1.3-linux-amd64.rpm",
		"Downright-0.1.3-linux-amd64.tar.gz",
		"Downright-0.1.3-linux-arm64-appdir.tar.gz",
		"Downright-0.1.3-linux-arm64-desktop-installer.tar.gz",
		"Downright-0.1.3-linux-arm64.deb",
		"Downright-0.1.3-linux-arm64.pkg.tar.zst",
		"Downright-0.1.3-linux-arm64.rpm",
		"Downright-0.1.3-linux-arm64.tar.gz",
		"Downright-0.1.3-windows-amd64-setup.exe",
		"Downright-0.1.3-windows-amd64.zip",
		"Downright-0.1.3-windows-arm64-setup.exe",
		"Downright-0.1.3-windows-arm64.zip",
		"SHA256SUMS",
	}
	assets := make([]github.ReleaseAsset, len(names))
	for i, n := range names {
		assets[i] = github.ReleaseAsset{Name: n}
	}

	cases := []struct {
		platform string
		arch     string
		want     string
	}{
		{"darwin", "arm64", "Downright-0.1.3-darwin-arm64-app.zip"},
		{"darwin", "amd64", "Downright-0.1.3-darwin-amd64-app.zip"},
		{"windows", "amd64", "Downright-0.1.3-windows-amd64.zip"},
		{"windows", "arm64", "Downright-0.1.3-windows-arm64.zip"},
		{"linux", "amd64", "Downright-0.1.3-linux-amd64.tar.gz"},
		{"linux", "arm64", "Downright-0.1.3-linux-arm64.tar.gz"},
	}

	for _, tc := range cases {
		idx := MatchReleaseAsset(wailsupdater.CheckRequest{
			Platform: tc.platform,
			Arch:     tc.arch,
		}, assets)
		if idx < 0 || idx >= len(assets) {
			t.Fatalf("MatchReleaseAsset(%s/%s) returned invalid index %d", tc.platform, tc.arch, idx)
		}
		if got := assets[idx].Name; got != tc.want {
			t.Fatalf("MatchReleaseAsset(%s/%s) = %q, want %q", tc.platform, tc.arch, got, tc.want)
		}
	}
}

func TestSetOnQuit(t *testing.T) {
	c, err := NewClient(Options{
		CurrentVersion: "0.1.0-dev",
		SkipRestart:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	called := false
	c.SetOnQuit(func() {
		called = true
	})
	c.host.Quit()
	if !called {
		t.Fatal("expected SetOnQuit callback to be invoked by hostBridge.Quit()")
	}
}

type releaseFixture struct {
	tag          string
	assetName    string
	assetBody    []byte
	checksumsTxt string
	sigHex       string
	includeSig   bool
}

func newMockReleaseServer(t *testing.T, fx releaseFixture) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/crueber/downright/releases/latest":
			assets := []map[string]any{
				{
					"id":           1,
					"name":         fx.assetName,
					"size":         len(fx.assetBody),
					"content_type": "application/octet-stream",
					"url":          srv.URL + "/assets/" + fx.assetName,
				},
				{
					"id":           2,
					"name":         "SHA256SUMS",
					"size":         len(fx.checksumsTxt),
					"content_type": "text/plain",
					"url":          srv.URL + "/assets/SHA256SUMS",
				},
			}
			if fx.includeSig {
				assets = append(assets, map[string]any{
					"id":           3,
					"name":         fx.assetName + ".sig",
					"size":         len(fx.sigHex),
					"content_type": "text/plain",
					"url":          srv.URL + "/assets/" + fx.assetName + ".sig",
				})
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":   fx.tag,
				"name":       fx.tag,
				"body":       "Release notes for " + fx.tag,
				"prerelease": false,
				"draft":      false,
				"assets":     assets,
			})
		case "/assets/" + fx.assetName:
			_, _ = w.Write(fx.assetBody)
		case "/assets/SHA256SUMS":
			_, _ = w.Write([]byte(fx.checksumsTxt))
		case "/assets/" + fx.assetName + ".sig":
			if !fx.includeSig {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write([]byte(fx.sigHex))
		default:
			http.NotFound(w, r)
		}
	}))
	return srv
}

func newTestClient(t *testing.T, srv *httptest.Server, pubHex, exePath string) *Client {
	t.Helper()
	c, err := NewClient(Options{
		CurrentVersion:   "0.1.0-dev",
		PublicKeyHex:     pubHex,
		BaseURL:          srv.URL,
		extraAllowedHost: strings.TrimPrefix(srv.URL, "https://"),
		HTTPTransport:    srv.Client().Transport,
		ExecutablePath:   exePath,
		SkipRestart:      true,
	})
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}
	return c
}
