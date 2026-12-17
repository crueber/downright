// Package updater provides allow-listed HTTPS update checking and
// fail-closed SHA-256 + Ed25519 verified self-updates via Wails v3's updater.
package updater

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// Compile-time release metadata (overridable via -ldflags).
var (
	Version         = "0.1.0-dev"
	UpdatePubKeyHex = ""
)

// GitHubRepo is the canonical GitHub repository for Downright releases.
const GitHubRepo = "crueber/downright"

var allowedHosts = map[string]bool{
	"api.github.com":                       true,
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

// AllowListTransport enforces HTTPS and restricts outbound requests (including
// redirects) exclusively to GitHub release hosts. extraAllowedHost is an
// unexported test-only hook for local httptest servers and cannot be widened
// through production construction paths.
type AllowListTransport struct {
	Base             http.RoundTripper
	extraAllowedHost string
}

// RoundTrip implements http.RoundTripper.
func (t *AllowListTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, errors.New("updater: nil request URL")
	}
	if err := t.validateURL(req.URL); err != nil {
		return nil, err
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

func (t *AllowListTransport) validateURL(u *url.URL) error {
	if !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("updater: disallowed scheme %q (only https is permitted)", u.Scheme)
	}
	host := strings.ToLower(u.Host)
	hostname := strings.ToLower(u.Hostname())
	if t.extraAllowedHost != "" {
		extra := strings.ToLower(t.extraAllowedHost)
		if host == extra || hostname == extra {
			return nil
		}
	}
	// Standard GitHub release hosts must match exact host (no unexpected port).
	if allowedHosts[host] {
		return nil
	}
	return fmt.Errorf("updater: host %q is not in the outbound allow-list", u.Host)
}
