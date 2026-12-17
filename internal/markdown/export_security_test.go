package markdown

import (
	"strings"
	"testing"
)

func TestExportHTML_SanitizesThemeTokensAndLocksDownCSP(t *testing.T) {
	res := Render("# Security\n\nBody.\n", defaultOpts())
	exported := ExportHTML("Export <Test>", res, map[string]string{
		"--dr-bg":       "#102030",
		"--dr-accent":   "</style><script>alert(1)</script>",
		"--dr-text":     "url(https://evil.test/px.png)",
		"--dr-border":   "red; } body { background: url(https://evil.test/x) }",
		"--evil-token":  "1; }</style><script>alert(2)</script>",
		"--dr-unknown":  "gradient",
		"--dr-lightbox": "rgba(0, 0, 0, 0.5)",
	}, "sans", "static", 720)

	if !strings.Contains(exported, "--dr-bg: #102030;") {
		t.Fatalf("safe token missing from export:\n%s", exported)
	}
	if strings.Contains(exported, "<script>") || strings.Contains(exported, "evil-token") ||
		strings.Contains(exported, "evil.test") || strings.Contains(exported, "--dr-accent:") ||
		strings.Contains(exported, "--dr-text:") || strings.Contains(exported, "--dr-border:") {
		t.Fatalf("unsafe token leaked into export:\n%s", exported)
	}
	meta := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline';`
	if !strings.Contains(exported, meta) {
		t.Fatalf("missing restrictive CSP meta in export:\n%s", exported)
	}
	cspLine := ""
	for _, line := range strings.Split(exported, "\n") {
		if strings.Contains(line, "Content-Security-Policy") {
			cspLine = line
			break
		}
	}
	for _, forbidden := range []string{"script-src 'self'", "script-src 'unsafe-inline'", "https:", "http:", "connect-src 'self'"} {
		if strings.Contains(cspLine, forbidden) {
			t.Errorf("export CSP contains unsafe directive %q: %s", forbidden, cspLine)
		}
	}
	if !strings.Contains(cspLine, "script-src 'none'") || !strings.Contains(cspLine, "connect-src 'none'") {
		t.Errorf("export CSP does not block scripts/network: %s", cspLine)
	}
}
