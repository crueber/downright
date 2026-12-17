package ui

import (
	"bytes"
	"encoding/json"
	"html"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/crueber/downright/frontend"
	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/markdown"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/theme"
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

func TestModalFocusTrapAndPreviewImageAccessibility(t *testing.T) {
	srcRoot := filepath.Join("..", "..", "frontend", "src")
	read := func(rel string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(srcRoot, rel))
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(raw)
	}

	trapSrc := read(filepath.Join("lib", "focusTrap.ts"))
	for _, required := range []string{
		"export function focusTrap",
		"ev.key === 'Escape'",
		"ev.key !== 'Tab'",
		"restore.isConnected",
	} {
		if !strings.Contains(trapSrc, required) {
			t.Fatalf("focusTrap.ts missing %q", required)
		}
	}

	modals := []struct {
		rel    string
		marker string
	}{
		{"components/SettingsSheet.svelte", `aria-modal="true"`},
		{"components/ShortcutsModal.svelte", `aria-modal="true"`},
		{"components/ImageLightbox.svelte", `aria-modal="true"`},
		{"components/UnsavedChangesModal.svelte", `aria-modal="true"`},
	}
	for _, modal := range modals {
		src := read(modal.rel)
		if !strings.Contains(src, modal.marker) || !strings.Contains(src, "use:focusTrap") {
			t.Errorf("%s must keep aria-modal and use the shared focusTrap action", modal.rel)
		}
	}

	previewSrc := read(filepath.Join("components", "PreviewPane.svelte"))
	for _, required := range []string{
		"function decoratePreviewImages",
		"img.closest('a')",
		"img.setAttribute('role', 'button')",
		"img.setAttribute('aria-label'",
		"function handlePreviewKeydown",
		"ev.key !== 'Enter' && ev.key !== ' '",
		"onkeydown={handlePreviewKeydown}",
	} {
		if !strings.Contains(previewSrc, required) {
			t.Errorf("PreviewPane.svelte missing standalone-image keyboard accessibility marker %q", required)
		}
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
	for _, selector := range []string{".topbar", ".tabbar", ".folder-rail", ".folder-sash", ".toc-rail", ".toc-sash", ".statusbar"} {
		if !strings.Contains(css, ".app-shell.is-focus-mode "+selector) {
			t.Fatalf("expected .app-shell.is-focus-mode to hide %s", selector)
		}
	}

	for _, required := range []string{".folder-rail", ".folder-sash", ".folder-tree", ".folder-file-row"} {
		if !strings.Contains(css, required) {
			t.Fatalf("expected %q rule in editorial.css", required)
		}
	}

	printIdx := strings.Index(css, "@media print")
	if printIdx == -1 {
		t.Fatalf("expected @media print in editorial.css")
	}
	printCSS := css[printIdx:]
	for _, hidden := range []string{".folder-rail", ".folder-sash", ".focus-exit-pill", ".focus-progress-track", ".modal-backdrop"} {
		if !strings.Contains(printCSS, hidden) {
			t.Fatalf("expected @media print to hide %s", hidden)
		}
	}
}

type staticAssetResolver struct {
	path string
}

func (r staticAssetResolver) ResolveLocalAsset(docID, relPath string) (string, error) {
	return r.path, nil
}

func TestSecurityMiddleware_AssetEndpointRestrictsImageTypes(t *testing.T) {
	tmp := t.TempDir()
	docDir := filepath.Join(tmp, "notes")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docDir, "notes.txt"), []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docDir, "page.html"), []byte("<script>alert(1)</script>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docDir, "vector.svg"), []byte("<svg onload=alert(1)/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docDir, "pic.png"), []byte{0x89, 0x50, 0x4E, 0x47}, 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := doc.NewManager(filepath.Join(tmp, "rec"), nil)
	defer mgr.CloseAll()
	opened, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	handler := SecurityMiddleware(mgr, func() bool { return false })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	// Non-image files inside the document directory must be forbidden.
	for _, name := range []string{"notes.txt", "page.html"} {
		u := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=" + url.QueryEscape(name)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
		if rec.Code != http.StatusForbidden {
			t.Errorf("GET %s = %d, want 403 (%s)", name, rec.Code, rec.Body.String())
		}
	}

	// Local SVG assets serve with sandbox + nosniff protections.
	svgURL := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=vector.svg"
	recSVG := httptest.NewRecorder()
	handler.ServeHTTP(recSVG, httptest.NewRequest(http.MethodGet, svgURL, nil))
	if recSVG.Code != http.StatusOK {
		t.Fatalf("GET vector.svg = %d (%s)", recSVG.Code, recSVG.Body.String())
	}
	if ct := recSVG.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/svg+xml") {
		t.Fatalf("vector.svg Content-Type = %q, want image/svg+xml", ct)
	}
	if nosniff := recSVG.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("vector.svg X-Content-Type-Options = %q, want nosniff", nosniff)
	}
	csp := recSVG.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") {
		t.Fatalf("vector.svg CSP = %q, want sandboxed policy", csp)
	}

	// Allowed raster image still serves with an explicit image content type.
	okURL := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=pic.png"
	recOK := httptest.NewRecorder()
	handler.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, okURL, nil))
	if recOK.Code != http.StatusOK {
		t.Fatalf("GET pic.png = %d (%s)", recOK.Code, recOK.Body.String())
	}
	if ct := recOK.Header().Get("Content-Type"); !strings.HasPrefix(ct, "image/png") {
		t.Fatalf("pic.png Content-Type = %q, want image/png", ct)
	}
	if nosniff := recOK.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("pic.png X-Content-Type-Options = %q, want nosniff", nosniff)
	}

	// A custom resolver returning a non-image path must also be rejected by the handler.
	secretPath := filepath.Join(docDir, "notes.txt")
	stub := SecurityMiddleware(staticAssetResolver{path: secretPath}, func() bool { return false })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("next handler should not be called")
	}))
	recStub := httptest.NewRecorder()
	stub.ServeHTTP(recStub, httptest.NewRequest(http.MethodGet, "/__downright_asset__?doc=x&path=y", nil))
	if recStub.Code != http.StatusForbidden {
		t.Fatalf("stub resolver text file = %d, want 403", recStub.Code)
	}
}

func TestSecurityMiddleware_AssetEndpointRejectsOversizedImage(t *testing.T) {
	tmp := t.TempDir()
	docDir := filepath.Join(tmp, "notes")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bigImg := filepath.Join(docDir, "huge.png")
	f, err := os.Create(bigImg)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(doc.MaxAssetBytes + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	mgr := doc.NewManager(filepath.Join(tmp, "rec"), nil)
	defer mgr.CloseAll()
	opened, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	handler := SecurityMiddleware(mgr, func() bool { return false })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	u := "/__downright_asset__?doc=" + url.QueryEscape(opened.ID) + "&path=huge.png"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, u, nil))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("GET oversized asset = %d, want 413 (%s)", rec.Code, rec.Body.String())
	}
}

func TestSecurityMiddlewareWithTheme_InjectsInitialTheme(t *testing.T) {
	baseHTML := `<!doctype html>
<html lang="en" data-theme="alabaster" data-theme-mode="light" data-prose="serif" data-viewer-width="static" data-editor-width="static">
<head><title>Downright</title></head>
<body><div id="app"></div></body>
</html>`
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/assets/app.js" {
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write([]byte("console.log('ok');"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(baseHTML))
	})

	activeTheme := theme.Theme{
		ID:     "charcoal",
		Name:   "Charcoal",
		Dark:   true,
		Source: theme.SourceBuiltin,
		Tokens: map[string]string{
			"--dr-bg":   "#18181B",
			"--dr-text": "#EBEAE4",
		},
	}
	cfg := config.Default()
	cfg.Theme = "charcoal"
	cfg.ProseFont = "sans"
	cfg.ViewerWidth = "fluid"

	handler := SecurityMiddlewareWithTheme(nil, nil, func() (theme.Theme, config.Config) {
		return activeTheme, cfg
	})(nextHandler)

	// 1. Built-in Charcoal theme stamped into <html> + #dr-boot-theme
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Fatalf("expected strict CSP header, got %q", rec.Header().Get("Content-Security-Policy"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		`data-theme="charcoal"`,
		`data-theme-mode="dark"`,
		`data-prose="sans"`,
		`data-viewer-width="fluid"`,
		`<style id="dr-boot-theme">`,
		`background:#18181B;color:#EBEAE4;color-scheme:dark`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in rewritten HTML:\n%s", want, body)
		}
	}

	// 2. Custom user theme injects safe tokens and strips unsafe CSS payloads
	activeTheme = theme.Theme{
		ID:     "midnight",
		Dark:   true,
		Source: theme.SourceUser,
		Tokens: map[string]string{
			"--dr-bg":     "#102030",
			"--dr-text":   "#F0F4F8",
			"--dr-accent": "</style><script>alert(1)</script>",
			"--tok-kw":    "url(javascript:alert(1))",
		},
	}
	recUser := httptest.NewRecorder()
	handler.ServeHTTP(recUser, httptest.NewRequest(http.MethodGet, "/index.html", nil))
	userBody := recUser.Body.String()
	if !strings.Contains(userBody, `--dr-bg:#102030`) || !strings.Contains(userBody, `background:#102030`) {
		t.Fatalf("expected custom user tokens in HTML:\n%s", userBody)
	}
	if strings.Contains(userBody, "<script>") || strings.Contains(userBody, "javascript:") {
		t.Fatalf("unsafe token value leaked into boot HTML:\n%s", userBody)
	}

	// 3. Non-HTML assets bypass rewriting
	recJS := httptest.NewRecorder()
	handler.ServeHTTP(recJS, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if recJS.Body.String() != "console.log('ok');" || strings.Contains(recJS.Body.String(), "dr-boot-theme") {
		t.Fatalf("asset response altered: %q", recJS.Body.String())
	}
}

func TestSecurityMiddlewareWithTheme_SanitizesMaliciousTokenKeysAndValues(t *testing.T) {
	baseHTML := `<!doctype html>
<html lang="en" data-theme="alabaster" data-theme-mode="light" data-prose="serif" data-viewer-width="static" data-editor-width="static">
<head><title>Downright</title></head>
<body><div id="app"></div></body>
</html>`
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(baseHTML))
	})
	hostile := theme.Theme{
		ID:     "hostile",
		Dark:   false,
		Source: theme.SourceUser,
		Tokens: map[string]string{
			"--dr-bg":             "#102030",
			"--dr-text":           "#F0F4F8",
			"--dr-surface":        "#111111",
			"--dr-accent":         "</style><script>alert(1)</script>",
			"--dr-border":         "red;} body { background:url(https://evil.test/x) }",
			"--dr-note":           "red; } </style><script>alert(2)</script>",
			"--evil-token":        "1; } body { display:none }",
			"--dr-unlisted-token": "#abcdef",
			"--dr-shadow":         "0 1px 2px rgba(0,0,0,.2)",
		},
	}
	handler := SecurityMiddlewareWithTheme(nil, nil, func() (theme.Theme, config.Config) {
		return hostile, config.Default()
	})(nextHandler)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`--dr-bg:#102030`, `--dr-text:#F0F4F8`, `--dr-surface:#111111`, `--dr-shadow:0 1px 2px rgba(0,0,0,.2)`} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected safe token %q in boot HTML:\n%s", want, body)
		}
	}
	for _, forbidden := range []string{"<script>", "javascript:", "evil.test", "--evil-token", "--dr-unlisted-token", "--dr-accent:", "--dr-border:", "--dr-note:", `</style><script>`} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("forbidden token content %q leaked into boot HTML:\n%s", forbidden, body)
		}
	}
	// The only closing </style> must belong to the injected boot style itself.
	if got := strings.Count(strings.ToLower(body), "</style>"); got != 1 {
		t.Fatalf("expected exactly 1 </style> in boot HTML, got %d:\n%s", got, body)
	}
}

func TestSecurityMiddlewareWithTheme_RealDistHTML(t *testing.T) {
	cfg := config.Default()
	cfg.Theme = "charcoal"
	mw := SecurityMiddlewareWithTheme(
		nil,
		func() bool { return false },
		func() (theme.Theme, config.Config) {
			return theme.Theme{
				ID:     "charcoal",
				Dark:   true,
				Source: theme.SourceBuiltin,
				Tokens: map[string]string{
					"--dr-bg":   "#18181B",
					"--dr-text": "#EBEAE4",
				},
			}, cfg
		},
	)

	assertCharcoalBootHTML := func(label string, h http.Handler) {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET / on %s returned %d", label, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `data-theme="charcoal"`) || !strings.Contains(body, `<style id="dr-boot-theme">:root{background:#18181B;`) {
			t.Fatalf("expected rewritten charcoal boot theme on %s, got:\n%s", label, body)
		}
	}

	rawHTML, err := os.ReadFile(filepath.Join("..", "..", "frontend", "index.html"))
	if err != nil {
		t.Fatalf("read frontend/index.html: %v", err)
	}
	assertCharcoalBootHTML(
		"frontend/index.html",
		mw(http.FileServer(http.FS(fstest.MapFS{"index.html": {Data: rawHTML}}))),
	)

	sub, err := fs.Sub(frontend.Dist, "dist")
	if err != nil {
		t.Fatalf("fs.Sub(frontend.Dist): %v", err)
	}
	if _, statErr := fs.Stat(sub, "index.html"); statErr == nil {
		assertCharcoalBootHTML("frontend.Dist", mw(http.FileServer(http.FS(sub))))
	}
}
