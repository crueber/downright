# Security Policy

## Supported Versions

Security fixes apply to the latest minor release of Downright on the `main` line and active `v*` release tags.

| Version | Supported |
|---|---|
| Latest `v0.x` / `v1.x` release | Yes |
| Older tags | Upgrade to latest release |

## Reporting a Vulnerability

**Do not open a public issue** for security vulnerabilities.

Report vulnerabilities privately to the maintainer:

- **GitHub Private Vulnerability Reporting:** Use the **Security → Advisories → Report a vulnerability** flow on `github.com/crueber/downright`.
- **Direct maintainer contact:** Contact Christopher Rueber (`crueber`) via the repository owner contact on `github.com/crueber` or `github.com/crueber`.

Please include:
1. Downright version and OS/architecture.
2. A minimal reproduction (e.g., a crafted `.md` file or CLI invocation).
3. Expected vs. actual behavior and potential impact.

### Response Window

- **Acknowledgement:** Within 72 hours.
- **Initial triage & severity assessment:** Within 7 days.
- **Fix & coordinated disclosure:** Target 30 days for high/critical issues (such as XSS/CSP bypasses, arbitrary file read/write outside opened paths, or update signature verification flaws).

## Scope & Threat Model

Downright treats every `.md` file, embedded raw HTML, SVG, Mermaid diagram, and KaTeX expression as **untrusted input**:

- Raw inline/block HTML is escaped by default. When the opt-in sanitized raw-HTML mode is enabled, rendered block HTML is filtered through a tightened `bluemonday` allow-list before reaching the WebView (no scripts, styles, SVG, or event handlers; raster-only data image URIs; links limited to `http`, `https`, and `mailto`). Markdown images are rewritten to the same-origin `/__downright_asset__` middleware, which confines resolution to the active document directory and rejects traversal, symlink escapes, non-image files, and oversized assets.
- The Wails WebView enforces a strict Content Security Policy via `internal/ui/middleware.go`: `default-src 'none'`, `script-src 'self'`, `style-src 'self' 'unsafe-inline'`, `font-src 'self' data:`, `img-src 'self' data:` (plus `https: http:` only when remote images are explicitly opted in), `connect-src 'self'` (local Wails IPC only), `object-src 'none'`, `frame-src 'none'`, `form-action 'none'`, and `base-uri 'none'`. Standalone HTML exports emit an even stricter meta CSP (`script-src 'none'`, `connect-src 'none'`, `img-src data:`).
- Untrusted outbound network traffic is gated at `0` bytes; remote images are blocked unless the user opts in. Automatic update checks are enabled by default (deferred about 1.5 s after launch, never blocking startup) and contact only allow-listed GitHub Releases; the user can disable them with one toggle in **Settings → Updates & Verification → Automatic Update Checks**. Release artifacts carry per-artifact `<artifact>.sig` Ed25519 sidecars over each artifact's SHA-256 digest plus a `SHA256SUMS` manifest; update checks verify the downloaded artifact against the `SHA256SUMS` digest and verify the Ed25519 `.sig` signature with the embedded public key, failing closed on unverified, unsigned, or tampered releases.
