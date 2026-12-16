package ui

import (
	"errors"
	"net/http"
	"strings"

	"github.com/crueber/downright/internal/doc"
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

// SecurityMiddleware wraps Wails' embedded asset server with strict CSP headers
// and path-confined serving for `/__downright_asset__` local document images.
func SecurityMiddleware(resolver AssetResolver, getRemoteImages func() bool) func(http.Handler) http.Handler {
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
			next.ServeHTTP(w, r)
		})
	}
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
		if errors.Is(err, doc.ErrUnsafeAssetPath) {
			http.Error(w, "forbidden asset path", http.StatusForbidden)
			return
		}
		http.Error(w, "asset not found", http.StatusNotFound)
		return
	}

	http.ServeFile(w, r, resolved)
}
