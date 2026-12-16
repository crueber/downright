package ops

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/crueber/downright/internal/config"
)

func newIsolatedService(t *testing.T) (*Service, string) {
	t.Helper()
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	svc, err := NewService(ServiceOptions{
		ConfigPath:     filepath.Join(root, "config.toml"),
		ThemesDir:      filepath.Join(root, "themes"),
		RecoveryDir:    filepath.Join(root, "recovery"),
		ExecutablePath: "/Applications/Downright.app/Contents/MacOS/Downright",
		SkipRestart:    true,
	})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	t.Cleanup(func() {
		_ = svc.Close()
	})
	return svc, root
}

func TestDocumentLifecycleSaveAndReload(t *testing.T) {
	svc, root := newIsolatedService(t)

	mdPath := filepath.Join(root, "notes.md")
	if err := os.WriteFile(mdPath, []byte("# Initial Title\n\nFirst paragraph.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	view, err := svc.OpenFile(mdPath)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	if view.Document.ID == "" || view.Document.Path != mdPath {
		t.Fatalf("unexpected Document metadata: %+v", view.Document)
	}
	if !strings.Contains(view.Render.HTML, "Initial Title") {
		t.Fatalf("expected rendered HTML to contain heading, got: %s", view.Render.HTML)
	}

	upd, err := svc.UpdateDocument(view.Document.ID, "# Initial Title\n\nUpdated paragraph.\n")
	if err != nil {
		t.Fatalf("UpdateDocument failed: %v", err)
	}
	if len(upd.Patches) == 0 {
		t.Fatal("expected non-empty BlockPatch list on content edit")
	}
	if !upd.Document.Dirty {
		t.Fatal("expected Document.Dirty=true after UpdateDocument")
	}

	saved, err := svc.SaveDocument(view.Document.ID)
	if err != nil {
		t.Fatalf("SaveDocument failed: %v", err)
	}
	if saved.Dirty {
		t.Fatal("expected Document.Dirty=false after SaveDocument")
	}

	diskBytes, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(diskBytes) != "# Initial Title\n\nUpdated paragraph.\n" {
		t.Fatalf("unexpected file contents on disk: %q", string(diskBytes))
	}

	// Simulate an external disk modification and reload.
	if err := os.WriteFile(mdPath, []byte("# External Edit\n\nReloaded body.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := svc.ReloadDocument(view.Document.ID)
	if err != nil {
		t.Fatalf("ReloadDocument failed: %v", err)
	}
	if !strings.Contains(reloaded.Render.HTML, "External Edit") {
		t.Fatalf("expected reloaded HTML to contain External Edit, got %s", reloaded.Render.HTML)
	}

	// SaveAs to a new path, search, and export HTML.
	copyPath := filepath.Join(root, "copy.md")
	if _, err := svc.SaveDocumentAs(view.Document.ID, copyPath); err != nil {
		t.Fatalf("SaveDocumentAs failed: %v", err)
	}
	matches, err := svc.Search(view.Document.ID, "Reloaded")
	if err != nil || len(matches) != 1 {
		t.Fatalf("Search unexpected result: matches=%+v err=%v", matches, err)
	}
	exported, err := svc.ExportHTML(view.Document.ID)
	if err != nil || !strings.Contains(exported, "<!DOCTYPE html>") || !strings.Contains(exported, "External Edit") {
		t.Fatalf("ExportHTML invalid: err=%v len=%d", err, len(exported))
	}

	if err := svc.CloseDocument(view.Document.ID); err != nil {
		t.Fatalf("CloseDocument failed: %v", err)
	}
}

func TestResolveLocalAssetPathTraversalDenied(t *testing.T) {
	svc, root := newIsolatedService(t)

	docDir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(filepath.Join(docDir, "images"), 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	imgPath := filepath.Join(docDir, "images", "diagram.png")
	secretPath := filepath.Join(root, "secret.txt")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgPath, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretPath, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	view, err := svc.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	resolved, err := svc.ResolveLocalAsset(view.Document.ID, "images/diagram.png")
	if err != nil {
		t.Fatalf("expected valid relative asset to resolve, got %v", err)
	}
	if resolved != imgPath {
		t.Fatalf("resolved = %q, want %q", resolved, imgPath)
	}

	for _, bad := range []string{"../secret.txt", "../../etc/passwd", "/etc/passwd"} {
		if got, err := svc.ResolveLocalAsset(view.Document.ID, bad); err == nil {
			t.Fatalf("expected traversal path %q to be denied, got %q", bad, got)
		}
	}
}

func TestValidateExternalURL(t *testing.T) {
	svc, _ := newIsolatedService(t)

	for _, good := range []string{
		"https://github.com/crueber/downright",
		"http://example.com/docs",
	} {
		if err := svc.ValidateExternalURL(good); err != nil {
			t.Errorf("ValidateExternalURL(%q) unexpected error: %v", good, err)
		}
	}

	for _, bad := range []string{
		"",
		"javascript:alert(1)",
		"JAVASCRIPT:alert(document.cookie)",
		"file:///etc/passwd",
		"data:text/html,<script>alert(1)</script>",
		"vbscript:msgbox(1)",
		"/relative/path",
		"https://",
	} {
		if err := svc.ValidateExternalURL(bad); err == nil {
			t.Errorf("ValidateExternalURL(%q) expected error, got nil", bad)
		}
	}
}

func TestStressDocumentAndConfigBootstrap(t *testing.T) {
	svc, _ := newIsolatedService(t)

	boot := svc.Bootstrap()
	if boot.Version == "" || len(boot.Themes) < 4 {
		t.Fatalf("unexpected Bootstrap state: version=%q themes=%d", boot.Version, len(boot.Themes))
	}

	view, err := svc.LoadStressDocument()
	if err != nil {
		t.Fatalf("LoadStressDocument failed: %v", err)
	}
	if len(view.Document.Content) < 400_000 {
		t.Fatalf("expected ~420 KB stress doc (>=400KB), got %d bytes", len(view.Document.Content))
	}

	cfg := svc.GetConfig()
	cfg.Theme = "charcoal"
	cfg.ViewerMaxWidth = 9999 // must clamp
	updated, err := svc.UpdateConfig(cfg)
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if updated.Theme != "charcoal" || updated.ViewerMaxWidth != config.MaxViewerMaxWidth {
		t.Fatalf("unexpected clamped config: %+v", updated)
	}
}

type countingTransport struct {
	calls atomic.Int64
	base  http.RoundTripper
}

func (c *countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	c.calls.Add(1)
	return c.base.RoundTrip(req)
}

func TestZeroOutboundNetworkOnUntrustedMarkdown(t *testing.T) {
	var serverHits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	origDefault := http.DefaultTransport
	counter := &countingTransport{base: origDefault}
	http.DefaultTransport = counter
	defer func() {
		http.DefaultTransport = origDefault
	}()

	svc, _ := newIsolatedService(t)

	untrusted := strings.Join([]string{
		"# Untrusted Input",
		"![remote](" + srv.URL + "/tracker.png)",
		`<img src="` + srv.URL + `/pixel.gif" />`,
		`<script>fetch("` + srv.URL + `/leak")</script>`,
		`[link](` + srv.URL + `/click)`,
		"",
		"```mermaid",
		"graph TD; A-->B;",
		"```",
		"$$E = mc^2$$",
	}, "\n")

	view, err := svc.OpenStdin("untrusted.md", untrusted)
	if err != nil {
		t.Fatalf("OpenStdin failed: %v", err)
	}
	_ = svc.RenderMarkdown(view.Document.ID, untrusted)
	if _, err := svc.UpdateDocument(view.Document.ID, untrusted+"\nmore text"); err != nil {
		t.Fatalf("UpdateDocument failed: %v", err)
	}
	if _, err := svc.Search(view.Document.ID, "Untrusted"); err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if _, err := svc.ExportHTML(view.Document.ID); err != nil {
		t.Fatalf("ExportHTML failed: %v", err)
	}

	if got := counter.calls.Load(); got != 0 {
		t.Fatalf("expected 0 outbound HTTP requests on untrusted Markdown, got %d", got)
	}
	if got := serverHits.Load(); got != 0 {
		t.Fatalf("expected 0 hits on remote server, got %d", got)
	}
}
