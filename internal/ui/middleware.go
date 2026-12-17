package ui

import (
	"bytes"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/theme"
)

// AssetResolver resolves document-relative local assets safely.
type AssetResolver interface {
	ResolveLocalAsset(docID, relPath string) (string, error)
}

// BuildCSP returns the strict WebView Content-Security-Policy header value.
// Remote network origins are completely disallowed unless remoteImages is enabled,
// in which case only image loads (https:/http:) are permitted.
func BuildCSP(remoteImages bool) string {
	imgSrc := "'self' data:"
	if remoteImages {
		imgSrc = "'self' data: https: http:"
	}
	return strings.Join([]string{
		"default-src 'none'",
		"script-src 'self'",
		"style-src 'self' 'unsafe-inline'",
		"font-src 'self' data:",
		"img-src " + imgSrc,
		"connect-src 'self'",
		"frame-src 'none'",
		"object-src 'none'",
		"form-action 'none'",
		"base-uri 'none'",
	}, "; ")
}

var htmlOpenTagRe = regexp.MustCompile(`(?is)<html\b[^>]*>`)

type bufferedResponseRecorder struct {
	header http.Header
	buf    bytes.Buffer
	status int
}

func (r *bufferedResponseRecorder) Header() http.Header {
	if r.header == nil {
		r.header = make(http.Header)
	}
	return r.header
}

func (r *bufferedResponseRecorder) WriteHeader(statusCode int) {
	if r.status == 0 {
		r.status = statusCode
	}
}

func (r *bufferedResponseRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.buf.Write(p)
}

// SecurityMiddleware wraps Wails' embedded asset server with strict CSP headers
// and path-confined serving for `/__downright_asset__` local document images.
func SecurityMiddleware(resolver AssetResolver, getRemoteImages func() bool) func(http.Handler) http.Handler {
	return SecurityMiddlewareWithTheme(resolver, getRemoteImages, nil)
}

// SecurityMiddlewareWithTheme adds startup theme injection onto served index.html so the
// WebView paints the configured theme on frame zero without a light/white flash.
func SecurityMiddlewareWithTheme(
	resolver AssetResolver,
	getRemoteImages func() bool,
	getStartupTheme func() (theme.Theme, config.Config),
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			remote := false
			if getRemoteImages != nil {
				remote = getRemoteImages()
			}
			w.Header().Set("Content-Security-Policy", BuildCSP(remote))
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Referrer-Policy", "no-referrer")

			if r.URL.Path == "/__downright_asset__" {
				serveLocalAsset(resolver, w, r)
				return
			}

			if getStartupTheme != nil &&
				(r.Method == http.MethodGet || r.Method == http.MethodHead) &&
				(r.URL.Path == "/" || r.URL.Path == "/index.html") {
				rec := &bufferedResponseRecorder{}
				next.ServeHTTP(rec, r)
				status := rec.status
				if status == 0 {
					status = http.StatusOK
				}
				contentType := strings.ToLower(rec.Header().Get("Content-Type"))
				for k, vals := range rec.Header() {
					w.Header()[k] = vals
				}
				if status == http.StatusOK && strings.Contains(contentType, "text/html") {
					t, cfg := getStartupTheme()
					rewritten := injectInitialThemeHTML(rec.buf.String(), t, cfg)
					w.Header().Set("Cache-Control", "no-store")
					w.Header().Set("Content-Length", strconv.Itoa(len(rewritten)))
					w.WriteHeader(status)
					if r.Method != http.MethodHead {
						_, _ = w.Write([]byte(rewritten))
					}
					return
				}
				w.WriteHeader(status)
				if r.Method != http.MethodHead {
					_, _ = w.Write(rec.buf.Bytes())
				}
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func injectInitialThemeHTML(rawHTML string, activeTheme theme.Theme, cfg config.Config) string {
	clamped := config.Clamp(cfg)
	themeID := strings.TrimSpace(activeTheme.ID)
	if themeID == "" {
		themeID = "alabaster"
	}
	mode := "light"
	defaultBg := "#FAF8F4"
	defaultFg := "#1C1B18"
	if activeTheme.Dark {
		mode = "dark"
		defaultBg = "#18181B"
		defaultFg = "#EBEAE4"
	}
	bg := theme.SanitizeTokenValue(activeTheme.Tokens["--dr-bg"])
	if bg == "" {
		bg = defaultBg
	}
	fg := theme.SanitizeTokenValue(activeTheme.Tokens["--dr-text"])
	if fg == "" {
		fg = defaultFg
	}

	prose := "serif"
	if clamped.ProseFont == "sans" {
		prose = "sans"
	}
	viewerWidth := "static"
	if clamped.ViewerWidth == "fluid" {
		viewerWidth = "fluid"
	}
	editorWidth := "static"
	if clamped.EditorWidth == "fluid" {
		editorWidth = "fluid"
	}

	htmlTag := fmt.Sprintf(
		`<html lang="en" data-theme="%s" data-theme-mode="%s" data-prose="%s" data-viewer-width="%s" data-editor-width="%s">`,
		stdhtml.EscapeString(themeID),
		mode,
		prose,
		viewerWidth,
		editorWidth,
	)

	var css strings.Builder
	css.WriteString(":root{background:")
	css.WriteString(bg)
	css.WriteString(";color:")
	css.WriteString(fg)
	css.WriteString(";color-scheme:")
	css.WriteString(mode)
	fmt.Fprintf(&css, ";--dr-viewer-max-width:%dpx;--dr-editor-max-width:%dpx;--dr-font-scale:%.2f",
		clamped.ViewerMaxWidth, clamped.EditorMaxWidth, float64(clamped.FontScale)/100.0)
	if activeTheme.Source != theme.SourceBuiltin && len(activeTheme.Tokens) > 0 {
		keys := make([]string, 0, len(activeTheme.Tokens))
		for k := range activeTheme.Tokens {
			if theme.IsSemanticTokenKey(k) {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			if safe := theme.SanitizeTokenValue(activeTheme.Tokens[k]); safe != "" {
				css.WriteByte(';')
				css.WriteString(k)
				css.WriteByte(':')
				css.WriteString(safe)
			}
		}
	}
	css.WriteString(";}html,body{background:")
	css.WriteString(bg)
	css.WriteString(";color:")
	css.WriteString(fg)
	css.WriteString(";}")

	bootStyle := `<style id="dr-boot-theme">` + css.String() + `</style>`
	out := htmlOpenTagRe.ReplaceAllLiteralString(rawHTML, htmlTag)
	if idx := strings.Index(strings.ToLower(out), "</head>"); idx != -1 {
		out = out[:idx] + bootStyle + out[idx:]
	}
	return out
}

func serveLocalAsset(resolver AssetResolver, w http.ResponseWriter, r *http.Request) {
	if resolver == nil {
		http.Error(w, "asset resolver unavailable", http.StatusNotFound)
		return
	}
	q := r.URL.Query()
	docID := q.Get("doc")
	relPath := q.Get("path")
	if docID == "" || relPath == "" {
		http.Error(w, "missing doc or path", http.StatusBadRequest)
		return
	}

	resolved, err := resolver.ResolveLocalAsset(docID, relPath)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	f, info, err := doc.OpenValidatedAsset(resolved)
	if err != nil {
		writeAssetError(w, err)
		return
	}
	defer f.Close()

	w.Header().Set("X-Content-Type-Options", "nosniff")
	if ct := assetContentType(f.Name()); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if strings.EqualFold(filepath.Ext(f.Name()), ".svg") {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	}
	http.ServeContent(w, r, filepath.Base(f.Name()), info.ModTime(), io.NewSectionReader(f, 0, info.Size()))
}

func writeAssetError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, doc.ErrAssetTooLarge):
		http.Error(w, "asset too large", http.StatusRequestEntityTooLarge)
	case errors.Is(err, doc.ErrUnsafeAssetPath):
		http.Error(w, "forbidden asset path", http.StatusForbidden)
	default:
		http.Error(w, "asset not found", http.StatusNotFound)
	}
}

func assetContentType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".avif":
		return "image/avif"
	case ".bmp":
		return "image/bmp"
	case ".svg":
		return "image/svg+xml"
	default:
		return ""
	}
}
