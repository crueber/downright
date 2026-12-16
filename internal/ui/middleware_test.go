package ui

import (
	"bytes"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/markdown"
	"github.com/crueber/downright/internal/ops"
)

func TestSecurityMiddleware_CSPAndAssetConfinement(t *testing.T) {
	tmp := t.TempDir()
	docDir := filepath.Join(tmp, "notes")
	if err := os.MkdirAll(filepath.Join(docDir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "hello.md")
	if err := os.WriteFile(mdPath, []byte("# Hello\n![pic](img/pic.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pngData := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
	if err := os.WriteFile(filepath.Join(docDir, "img", "pic.png"), pngData, 0o644); err != nil {
		t.Fatal(err)
	}
	secretPath := filepath.Join(tmp, "secret.txt")
	if err := os.WriteFile(secretPath, []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := doc.NewManager(filepath.Join(tmp, "rec"), nil)
	defer mgr.CloseAll()
	opened, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	remoteAllowed := false
	handler := SecurityMiddleware(mgr, func() bool { return remoteAllowed })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))

	// 1. Default CSP blocks remote images
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "img-src 'self' data:;") {
		t.Fatalf("expected strict default img-src, got %q", csp)
	}
	if strings.Contains(csp, "https:") {
		t.Fatalf("unexpected https: in default CSP %q", csp)
	}

	// 2. When remoteImages=true, only img-src expands
	remoteAllowed = true
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req)
	csp2 := rec2.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp2, "img-src 'self' data: https: http:;") {
		t.Fatalf("expected expanded img-src when enabled, got %q", csp2)
	}

	// 3. Valid document-relative asset succeeds
	assetURL := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=" + url.QueryEscape("img/pic.png")
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, assetURL, nil))
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 for local asset, got %d (%s)", rec3.Code, rec3.Body.String())
	}

	// 4. Path traversal outside BaseDir returns 403 Forbidden
	escapeURL := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=" + url.QueryEscape("../secret.txt")
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, httptest.NewRequest(http.MethodGet, escapeURL, nil))
	if rec4.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for traversal path, got %d", rec4.Code)
	}
}

func TestPreviewCSS_InvariantScrollGeometry(t *testing.T) {
	cssPath := filepath.Join("..", "..", "frontend", "src", "styles", "editorial.css")
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("read %s: %v", cssPath, err)
	}
	css := string(raw)

	if strings.Contains(css, "content-visibility: auto") {
		t.Fatalf("editorial.css must not use content-visibility: auto (causes scrollHeight desync during scrollbar drag)")
	}
	if strings.Contains(css, "contain-intrinsic-size") {
		t.Fatalf("editorial.css must not use contain-intrinsic-size (causes scrollHeight mutation during scrollbar drag)")
	}
	if !strings.Contains(css, "overflow-anchor: none") {
		t.Fatalf("editorial.css must set overflow-anchor: none on .preview-pane")
	}
}

func TestLightboxCSS_NoStretchingAndPrintHidden(t *testing.T) {
	cssPath := filepath.Join("..", "..", "frontend", "src", "styles", "editorial.css")
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("read %s: %v", cssPath, err)
	}
	css := string(raw)

	ruleRe := regexp.MustCompile(`(?s)\.lightbox-img\s*\{([^}]*)\}`)
	matches := ruleRe.FindAllStringSubmatch(css, -1)
	if len(matches) == 0 {
		t.Fatalf("expected .lightbox-img rule in editorial.css")
	}
	foundBaseRule := false
	for _, m := range matches {
		body := m[1]
		if strings.Contains(body, "width: auto;") &&
			strings.Contains(body, "height: auto;") &&
			strings.Contains(body, "object-fit: contain;") {
			foundBaseRule = true
			break
		}
	}
	if !foundBaseRule {
		t.Fatalf("expected a .lightbox-img rule with width: auto;, height: auto;, and object-fit: contain;")
	}

	printIdx := strings.Index(css, "@media print")
	if printIdx == -1 || !strings.Contains(css[printIdx:], ".lightbox-backdrop") {
		t.Fatalf("expected @media print in editorial.css to hide .lightbox-backdrop")
	}
}

func TestAppService_RenderDocument_IncrementalSlimPayload(t *testing.T) {
	tmp := t.TempDir()
	svc, err := ops.NewService(ops.ServiceOptions{
		ConfigPath:  filepath.Join(tmp, "config.toml"),
		ThemesDir:   filepath.Join(tmp, "themes"),
		RecoveryDir: filepath.Join(tmp, "recovery"),
		SkipRestart: true,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer func() { _ = svc.Close() }()

	appSvc := NewAppService(svc)
	initial := "# Title\n\nFirst paragraph.\n\nSecond paragraph.\n"
	view, err := svc.OpenStdin("live.md", initial)
	if err != nil {
		t.Fatalf("OpenStdin: %v", err)
	}

	cfg := config.Default()
	edited := "# Title\n\nFirst paragraph edited.\n\nSecond paragraph.\n"
	res1, err := appSvc.RenderDocument(view.Document.ID, edited, cfg, false)
	if err != nil {
		t.Fatalf("RenderDocument(edited): %v", err)
	}
	if !res1.Incremental || res1.FullReplace {
		t.Fatalf("expected slim incremental payload, got incremental=%v fullReplace=%v", res1.Incremental, res1.FullReplace)
	}
	if len(res1.Patches) != 1 {
		t.Fatalf("expected 1 block patch, got %d", len(res1.Patches))
	}
	if res1.HTML != "" || len(res1.Chunks) != 0 || len(res1.Blocks) != 0 {
		t.Fatalf("expected HTML/Chunks/Blocks omitted in incremental payload, got len(html)=%d chunks=%d blocks=%d",
			len(res1.HTML), len(res1.Chunks), len(res1.Blocks))
	}

	blankInserted := "# Title\n\nFirst paragraph edited.\n\n\nSecond paragraph.\n"
	res2, err := appSvc.RenderDocument(view.Document.ID, blankInserted, cfg, false)
	if err != nil {
		t.Fatalf("RenderDocument(blank): %v", err)
	}
	if !res2.Incremental || res2.Patches == nil || len(res2.Patches) != 0 || res2.LineShiftDelta != 1 {
		t.Fatalf("expected incremental empty patches with LineShiftDelta=1, got %+v", res2)
	}
	rawJSON, err := json.Marshal(res2)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	s := string(rawJSON)
	if !strings.Contains(s, `"incremental":true`) || !strings.Contains(s, `"patches":[]`) {
		t.Fatalf("unexpected incremental JSON: %s", s)
	}
}

func TestSecurityMiddleware_PercentEncodedLocalAssetsEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	docDir := filepath.Join(tmp, "Rolemaster 2nd - Sea Law")
	imgDir := filepath.Join(docDir, "maps and illustrations")
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdSrc := "# Sea Law\n\n![Illustration — image 006](maps%20and%20illustrations/illustration-p006-1.jpg)\n"
	mdPath := filepath.Join(docDir, "Sea Law.md")
	if err := os.WriteFile(mdPath, []byte(mdSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	wantImg := []byte{0xFF, 0xD8, 0xFF, 0xE0, 'J', 'F', 'I', 'F'}
	if err := os.WriteFile(filepath.Join(imgDir, "illustration-p006-1.jpg"), wantImg, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "secret.txt"), []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := doc.NewManager(filepath.Join(tmp, "rec"), nil)
	defer mgr.CloseAll()
	opened, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	handler := SecurityMiddleware(mgr, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))

	srcRe := regexp.MustCompile(`<img[^>]+src="([^"]+)"`)
	for _, rawHTML := range []string{"sanitized", "escaped"} {
		res := markdown.Render(mdSrc, markdown.Options{
			DocID:        opened.ID,
			RawHTML:      rawHTML,
			RemoteImages: false,
		})
		m := srcRe.FindStringSubmatch(res.HTML)
		if len(m) != 2 {
			t.Fatalf("rawHTML=%s: expected rewritten img src in %s", rawHTML, res.HTML)
		}
		assetURL := html.UnescapeString(m[1])
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, assetURL, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("rawHTML=%s: GET %s returned %d (%s)", rawHTML, assetURL, rec.Code, rec.Body.String())
		}
		if !bytes.Equal(rec.Body.Bytes(), wantImg) {
			t.Fatalf("rawHTML=%s: served bytes mismatch: got %x, want %x", rawHTML, rec.Body.Bytes(), wantImg)
		}
	}

	// Encoded traversal attempt must return 403 Forbidden
	badURL := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=" + url.QueryEscape("..%2Fsecret.txt")
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, badURL, nil))
	if recBad.Code != http.StatusForbidden {
		t.Fatalf("encoded traversal returned %d, want 403", recBad.Code)
	}
}

func TestFocusModeAndShortcutsCSS_GeometryAndPrint(t *testing.T) {
	cssPath := filepath.Join("..", "..", "frontend", "src", "styles", "editorial.css")
	raw, err := os.ReadFile(cssPath)
	if err != nil {
		t.Fatalf("read editorial.css: %v", err)
	}
	css := string(raw)

	for _, required := range []string{
		".app-shell.is-focus-mode",
		".focus-exit-pill",
		".shortcuts-sheet",
		".kbd-key",
	} {
		if !strings.Contains(css, required) {
			t.Fatalf("expected %q rule in editorial.css", required)
		}
	}

	focusHideRe := regexp.MustCompile(`(?s)\.app-shell\.is-focus-mode\s+\.topbar[^{]*\{([^}]*)\}`)
	m := focusHideRe.FindStringSubmatch(css)
	if len(m) != 2 || !strings.Contains(m[1], "display: none;") {
		t.Fatalf("expected .app-shell.is-focus-mode rule hiding chrome with display: none;")
	}
	for _, selector := range []string{".topbar", ".tabbar", ".toc-rail", ".toc-sash", ".statusbar"} {
		if !strings.Contains(css, ".app-shell.is-focus-mode "+selector) {
			t.Fatalf("expected .app-shell.is-focus-mode to hide %s", selector)
		}
	}

	printIdx := strings.Index(css, "@media print")
	if printIdx == -1 {
		t.Fatalf("expected @media print in editorial.css")
	}
	printCSS := css[printIdx:]
	for _, hidden := range []string{".focus-exit-pill", ".focus-progress-track", ".modal-backdrop"} {
		if !strings.Contains(printCSS, hidden) {
			t.Fatalf("expected @media print to hide %s", hidden)
		}
	}
}
