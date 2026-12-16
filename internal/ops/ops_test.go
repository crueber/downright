package ops

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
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

func TestDirtyDocumentsAndDiscardDirtyDocuments(t *testing.T) {
	svc, root := newIsolatedService(t)

	cleanPath := filepath.Join(root, "clean.md")
	if err := os.WriteFile(cleanPath, []byte("# Clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cleanView, err := svc.OpenFile(cleanPath)
	if err != nil {
		t.Fatal(err)
	}
	dirtyView, err := svc.CreateUntitled()
	if err != nil {
		t.Fatal(err)
	}

	if svc.HasDirtyDocuments() {
		t.Fatal("expected HasDirtyDocuments=false before edits")
	}

	if _, err := svc.UpdateDocument(dirtyView.Document.ID, "# Unsaved Draft\n"); err != nil {
		t.Fatal(err)
	}
	if !svc.HasDirtyDocuments() {
		t.Fatal("expected HasDirtyDocuments=true after edit")
	}
	dirtyDocs := svc.DirtyDocuments()
	if len(dirtyDocs) != 1 || dirtyDocs[0].ID != dirtyView.Document.ID {
		t.Fatalf("DirtyDocuments = %+v, want [%s]", dirtyDocs, dirtyView.Document.ID)
	}

	if err := svc.FlushAllSwaps(); err != nil {
		t.Fatalf("FlushAllSwaps failed: %v", err)
	}
	swapFile := filepath.Join(root, "recovery", dirtyView.Document.ID+".swap.json")
	if _, err := os.Stat(swapFile); err != nil {
		t.Fatalf("expected swap file %q after FlushAllSwaps: %v", swapFile, err)
	}

	if err := svc.DiscardDirtyDocuments(); err != nil {
		t.Fatalf("DiscardDirtyDocuments failed: %v", err)
	}
	if svc.HasDirtyDocuments() {
		t.Fatal("expected HasDirtyDocuments=false after DiscardDirtyDocuments")
	}
	if _, err := os.Stat(swapFile); !os.IsNotExist(err) {
		t.Fatalf("expected swap file removed after DiscardDirtyDocuments, stat err=%v", err)
	}
	if docs := svc.Bootstrap().Documents; len(docs) != 1 || docs[0].ID != cleanView.Document.ID {
		t.Fatalf("expected clean document %q to remain open, got %+v", cleanView.Document.ID, docs)
	}
}

func TestRecentFilesLifecycle(t *testing.T) {
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	cfgPath := filepath.Join(root, "config.toml")
	svc, err := NewService(ServiceOptions{
		ConfigPath:  cfgPath,
		ThemesDir:   filepath.Join(root, "themes"),
		RecoveryDir: filepath.Join(root, "recovery"),
		SkipRestart: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	var callbackCount atomic.Int32
	svc.SetOnRecentChanged(func(_ []config.RecentFile) {
		callbackCount.Add(1)
	})

	// Open 12 files on disk; only the last 10 should remain in MRU order.
	paths := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		p := filepath.Join(root, fmt.Sprintf("doc-%02d.md", i))
		if err := os.WriteFile(p, []byte(fmt.Sprintf("# Doc %d\n", i)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
		if _, err := svc.OpenFile(p); err != nil {
			t.Fatalf("OpenFile(%q) failed: %v", p, err)
		}
	}

	// Non-disk docs must NOT pollute recent history.
	if _, err := svc.OpenStdin("piped.md", "# Stdin"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateUntitled(); err != nil {
		t.Fatal(err)
	}

	// SaveDocumentAs creates a new on-disk doc and records it at index 0.
	unt, err := svc.CreateUntitled()
	if err != nil {
		t.Fatal(err)
	}
	savedAsPath := filepath.Join(root, "saved-draft.md")
	if _, err := svc.SaveDocumentAs(unt.Document.ID, savedAsPath); err != nil {
		t.Fatalf("SaveDocumentAs failed: %v", err)
	}

	recent := svc.RecentFiles()
	if len(recent) != config.MaxRecentFiles {
		t.Fatalf("len(RecentFiles) = %d, want %d", len(recent), config.MaxRecentFiles)
	}
	if recent[0].Path != savedAsPath {
		t.Fatalf("recent[0] = %q, want %q", recent[0].Path, savedAsPath)
	}
	// doc-01..doc-03 were evicted once 12 files + saved-draft.md were recorded; doc-04 is oldest retained.
	if recent[len(recent)-1].Path != paths[3] {
		t.Fatalf("oldest retained recent = %q, want %q", recent[len(recent)-1].Path, paths[3])
	}

	// Re-opening an older file bumps it to index 0 without duplicating.
	if _, err := svc.OpenFile(paths[5]); err != nil {
		t.Fatal(err)
	}
	if got := svc.RecentFiles(); got[0].Path != paths[5] || len(got) != config.MaxRecentFiles {
		t.Fatalf("re-open did not promote %q to index 0 cleanly: %+v", paths[5], got)
	}

	if err := svc.Close(); err != nil {
		t.Fatal(err)
	}

	// Restart a new Service pointing at same config dir -> recent history must persist in Bootstrap.
	svc2, err := NewService(ServiceOptions{
		ConfigPath:  cfgPath,
		ThemesDir:   filepath.Join(root, "themes"),
		RecoveryDir: filepath.Join(root, "recovery"),
		SkipRestart: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc2.Close() }()

	boot := svc2.Bootstrap()
	if len(boot.RecentFiles) != config.MaxRecentFiles || boot.RecentFiles[0].Path != paths[5] {
		t.Fatalf("persisted Bootstrap.RecentFiles mismatch: %+v", boot.RecentFiles)
	}

	afterRemove, err := svc2.RemoveRecentFile(paths[5])
	if err != nil || len(afterRemove) != config.MaxRecentFiles-1 {
		t.Fatalf("RemoveRecentFile failed: len=%d err=%v", len(afterRemove), err)
	}
	if err := svc2.ClearRecentFiles(); err != nil {
		t.Fatalf("ClearRecentFiles failed: %v", err)
	}
	if remaining := svc2.RecentFiles(); len(remaining) != 0 {
		t.Fatalf("expected 0 recent files after ClearRecentFiles, got %+v", remaining)
	}
	if callbackCount.Load() == 0 {
		t.Fatal("expected OnRecentChanged callbacks to fire")
	}
}

func TestPlainTextAndUnsupportedFiles(t *testing.T) {
	svc, root := newIsolatedService(t)

	txtPath := filepath.Join(root, "plain-notes.txt")
	if err := os.WriteFile(txtPath, []byte("# Literal Heading\n\nSecond line.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	view, err := svc.OpenFile(txtPath)
	if err != nil {
		t.Fatalf("OpenFile(%q) failed: %v", txtPath, err)
	}
	if view.Document.Kind != doc.KindPlainText {
		t.Fatalf("Document.Kind = %q, want %q", view.Document.Kind, doc.KindPlainText)
	}
	if view.Render.HTML != "" {
		t.Fatalf("expected empty HTML for plain text file, got %q", view.Render.HTML)
	}
	if view.Render.Stats.Lines != 3 || view.Render.Stats.Words != 5 {
		t.Fatalf("unexpected plain text stats: %+v", view.Render.Stats)
	}

	upd, err := svc.UpdateDocument(view.Document.ID, "# Still Literal\n**Not bold**\n")
	if err != nil {
		t.Fatalf("UpdateDocument plain text failed: %v", err)
	}
	if upd.Render.HTML != "" || !upd.Document.Dirty {
		t.Fatalf("unexpected plain text update result: html=%q dirty=%v", upd.Render.HTML, upd.Document.Dirty)
	}
	matches, err := svc.Search(view.Document.ID, "Literal")
	if err != nil || len(matches) != 1 {
		t.Fatalf("Search on plain text failed: matches=%+v err=%v", matches, err)
	}
	if _, err := svc.SaveDocument(view.Document.ID); err != nil {
		t.Fatalf("SaveDocument plain text failed: %v", err)
	}

	badPath := filepath.Join(root, "photo.png")
	if err := os.WriteFile(badPath, []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenFile(badPath); !errors.Is(err, doc.ErrUnsupportedFileType) {
		t.Fatalf("OpenFile(%q) err = %v, want ErrUnsupportedFileType", badPath, err)
	}
	for _, r := range svc.RecentFiles() {
		if r.Path == badPath {
			t.Fatalf("unsupported file %q should not be recorded in RecentFiles", badPath)
		}
	}
}

func TestServiceOpenMostRecentMarkdown(t *testing.T) {
	root := t.TempDir()
	cfgPath := filepath.Join(root, "config.toml")
	recentPath := filepath.Join(root, "recent.json")
	themesDir := filepath.Join(root, "themes")
	recDir := filepath.Join(root, "recovery")

	newSvc := func() *Service {
		svc, err := NewService(ServiceOptions{
			ConfigPath:  cfgPath,
			RecentPath:  recentPath,
			ThemesDir:   themesDir,
			RecoveryDir: recDir,
			SkipRestart: true,
		})
		if err != nil {
			t.Fatalf("NewService: %v", err)
		}
		t.Cleanup(func() { _ = svc.Close() })
		return svc
	}

	svc0 := newSvc()
	if view, ok := svc0.OpenMostRecentMarkdown(); ok || view.Document != nil {
		t.Fatalf("expected (zero, false) when recent history is empty, got (%+v, %v)", view, ok)
	}

	olderPath := filepath.Join(root, "older.md")
	newerPath := filepath.Join(root, "newer.md")
	txtPath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(olderPath, []byte("# Older\n\nEarlier doc.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newerPath, []byte("# Newer\n\nLatest markdown.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("plain notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{olderPath, newerPath, txtPath} {
		if _, err := svc0.OpenFile(p); err != nil {
			t.Fatalf("OpenFile(%q): %v", p, err)
		}
	}

	// Simulate app restart: skips newer non-markdown notes.txt, opens newer.md without reordering recent history.
	svc1 := newSvc()
	view1, ok := svc1.OpenMostRecentMarkdown()
	if !ok || view1.Document == nil {
		t.Fatal("expected OpenMostRecentMarkdown to succeed")
	}
	if view1.Document.Kind != doc.KindMarkdown || filepath.Base(view1.Document.Path) != "newer.md" || view1.Render.HTML == "" {
		t.Fatalf("unexpected document opened: %+v html=%q", view1.Document, view1.Render.HTML)
	}
	rec1 := svc1.RecentFiles()
	if len(rec1) != 3 || filepath.Base(rec1[0].Path) != "notes.txt" || filepath.Base(rec1[1].Path) != "newer.md" || filepath.Base(rec1[2].Path) != "older.md" {
		t.Fatalf("OpenMostRecentMarkdown mutated RecentFiles order unexpectedly: %+v", rec1)
	}

	// Delete newer.md on disk -> skips missing newer.md and opens older.md, still leaving recent history intact.
	if err := os.Remove(newerPath); err != nil {
		t.Fatal(err)
	}
	svc2 := newSvc()
	view2, ok := svc2.OpenMostRecentMarkdown()
	if !ok || view2.Document == nil || filepath.Base(view2.Document.Path) != "older.md" {
		t.Fatalf("expected fallback to older.md, got (%+v, %v)", view2, ok)
	}
	if rec2 := svc2.RecentFiles(); len(rec2) != 3 {
		t.Fatalf("expected RecentFiles length 3 to stay unmutated, got %+v", rec2)
	}

	// Delete older.md as well -> returns (_, false).
	if err := os.Remove(olderPath); err != nil {
		t.Fatal(err)
	}
	svc3 := newSvc()
	if view3, ok := svc3.OpenMostRecentMarkdown(); ok || view3.Document != nil {
		t.Fatalf("expected (zero, false) when all recent markdown docs are missing, got (%+v, %v)", view3, ok)
	}
}

func TestServiceActiveTheme(t *testing.T) {
	svc, _ := newIsolatedService(t)
	if got := svc.ActiveTheme(); got.ID != "alabaster" || got.Dark {
		t.Fatalf("default ActiveTheme = %+v, want alabaster", got)
	}
	cfg := svc.GetConfig()
	cfg.Theme = "charcoal"
	if _, err := svc.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got := svc.ActiveTheme(); got.ID != "charcoal" || !got.Dark || got.Tokens["--dr-bg"] != "#18181B" {
		t.Fatalf("charcoal ActiveTheme = %+v", got)
	}
	cfg.Theme = "nonexistent-theme"
	if _, err := svc.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if got := svc.ActiveTheme(); got.ID != "alabaster" {
		t.Fatalf("unknown theme fallback = %+v, want alabaster", got)
	}
}
