package theme

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestBuiltinThemesTokensAndWCAG(t *testing.T) {
	mgr := NewManager("")
	themes := mgr.List()
	if len(themes) != 4 {
		t.Fatalf("expected 4 builtin themes, got %d", len(themes))
	}

	wantIDs := []string{"alabaster", "charcoal", "sepia", "high-contrast"}
	for i, id := range wantIDs {
		if themes[i].ID != id {
			t.Errorf("themes[%d].ID = %q, want %q", i, themes[i].ID, id)
		}
		if themes[i].Source != SourceBuiltin {
			t.Errorf("%s Source = %q, want builtin", id, themes[i].Source)
		}
		if themes[i].Version != CurrentVersion {
			t.Errorf("%s Version = %d, want %d", id, themes[i].Version, CurrentVersion)
		}
		for _, key := range SemanticTokenKeys {
			if strings.TrimSpace(themes[i].Tokens[key]) == "" {
				t.Errorf("%s missing semantic token %q", id, key)
			}
		}

		// WCAG 2.2 AA: text/bg >= 4.5:1
		textRatio, err := ContrastRatio(themes[i].Tokens["--dr-text"], themes[i].Tokens["--dr-bg"])
		if err != nil {
			t.Fatalf("%s text ContrastRatio error: %v", id, err)
		}
		if textRatio < 4.5 {
			t.Errorf("%s text/bg contrast ratio = %.2f, want >= 4.5", id, textRatio)
		}

		// WCAG 2.2 AA: muted/bg >= 4.5:1
		mutedRatio, err := ContrastRatio(themes[i].Tokens["--dr-muted"], themes[i].Tokens["--dr-bg"])
		if err != nil {
			t.Fatalf("%s muted ContrastRatio error: %v", id, err)
		}
		if mutedRatio < 4.5 {
			t.Errorf("%s muted/bg contrast ratio = %.2f, want >= 4.5", id, mutedRatio)
		}

		// WCAG 2.2 AA: accent on bg >= 3.0:1 and accent-ink on accent >= 3.0:1
		accentBgRatio, err := ContrastRatio(themes[i].Tokens["--dr-accent"], themes[i].Tokens["--dr-bg"])
		if err != nil {
			t.Fatalf("%s accent/bg ContrastRatio error: %v", id, err)
		}
		if accentBgRatio < 3.0 {
			t.Errorf("%s accent/bg contrast ratio = %.2f, want >= 3.0", id, accentBgRatio)
		}

		accentInkRatio, err := ContrastRatio(themes[i].Tokens["--dr-accent-ink"], themes[i].Tokens["--dr-accent"])
		if err != nil {
			t.Fatalf("%s accent-ink/accent ContrastRatio error: %v", id, err)
		}
		if accentInkRatio < 3.0 {
			t.Errorf("%s accent-ink/accent contrast ratio = %.2f, want >= 3.0", id, accentInkRatio)
		}
	}
}

func TestContrastRatioKnownValues(t *testing.T) {
	ratio, err := ContrastRatio("#000000", "#FFFFFF")
	if err != nil {
		t.Fatal(err)
	}
	if ratio < 20.99 || ratio > 21.01 {
		t.Fatalf("black/white ratio = %.4f, want 21.0", ratio)
	}

	shortRatio, err := ContrastRatio("#000", "#fff")
	if err != nil {
		t.Fatal(err)
	}
	if shortRatio < 20.99 || shortRatio > 21.01 {
		t.Fatalf("#000/#fff ratio = %.4f, want 21.0", shortRatio)
	}

	if _, err := ContrastRatio("not-a-hex", "#fff"); err == nil {
		t.Fatalf("expected error for invalid hex")
	}
}

func TestSanitizeCustomCSS(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		forbidden []string
		mustKeep  string
	}{
		{
			name:      "import rule",
			in:        `@import url("https://evil.example/track.css"); .dr-prose { line-height: 1.8; }`,
			forbidden: []string{"@import", "evil.example"},
			mustKeep:  "line-height: 1.8",
		},
		{
			name:      "obfuscated import and expression",
			in:        `/* c */ @\69mport "http://evil.com/a.css"; div { width: expr\65ssion(alert(1)); }`,
			forbidden: []string{"evil.com", "expression(", "@import"},
		},
		{
			name:      "remote url variants",
			in:        `body { background: url(https://tracker.test/p.png); border-image: url(//cdn.test/b.png); list-style: url('http://x.test/1'); }`,
			forbidden: []string{"tracker.test", "cdn.test", "x.test", "https://", "http://"},
		},
		{
			name:      "style tag breakout",
			in:        `.a { color: red; } </style><script>alert(1)</script>`,
			forbidden: []string{"</style"},
		},
		{
			name:     "safe local and data image allowed",
			in:       `.dr-prose { background: url("data:image/png;base64,AAAA"); color: #111; }`,
			mustKeep: "data:image/png;base64,AAAA",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := SanitizeCustomCSS(tc.in)
			lower := strings.ToLower(out)
			for _, bad := range tc.forbidden {
				if strings.Contains(lower, strings.ToLower(bad)) {
					t.Errorf("sanitized CSS still contains %q: %s", bad, out)
				}
			}
			if tc.mustKeep != "" && !strings.Contains(out, tc.mustKeep) {
				t.Errorf("sanitized CSS missing %q: %s", tc.mustKeep, out)
			}
		})
	}
}

func TestUserThemesAndWatch(t *testing.T) {
	dir := t.TempDir()
	jsonTheme := `{
  "version": 1,
  "id": "nord-custom",
  "name": "Nord Custom",
  "short": "Nord",
  "dark": true,
  "tokens": { "--dr-bg": "#2E3440", "--dr-text": "#ECEFF4" },
  "customCss": "@import 'https://evil.test/x.css'; .dr-prose { letter-spacing: 0.01em; }"
}`
	if err := os.WriteFile(filepath.Join(dir, "nord.json"), []byte(jsonTheme), 0o644); err != nil {
		t.Fatal(err)
	}

	// Attempt to shadow builtin ID should be ignored
	shadowTheme := `{"id": "alabaster", "name": "Fake", "tokens": {"--dr-bg": "#000000"}}`
	if err := os.WriteFile(filepath.Join(dir, "shadow.json"), []byte(shadowTheme), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(dir)
	got, ok := mgr.Get("nord-custom")
	if !ok {
		t.Fatalf("expected nord-custom theme to load")
	}
	if got.Source != SourceUser || got.Tokens["--dr-bg"] != "#2E3440" {
		t.Fatalf("unexpected user theme: %+v", got)
	}
	if got.Tokens["--dr-accent"] == "" {
		t.Fatalf("expected missing tokens filled from charcoal baseline")
	}
	if strings.Contains(got.CustomCSS, "evil.test") {
		t.Fatalf("user CustomCSS was not sanitized: %q", got.CustomCSS)
	}
	if !strings.Contains(got.CustomCSS, "letter-spacing: 0.01em") {
		t.Fatalf("valid CustomCSS rule dropped: %q", got.CustomCSS)
	}

	// Ensure Get returns defensive copy
	got.Tokens["--dr-bg"] = "#123456"
	got2, _ := mgr.Get("nord-custom")
	if got2.Tokens["--dr-bg"] != "#2E3440" {
		t.Fatalf("mutating returned theme mutated manager state")
	}

	// Built-in should remain intact
	alab, ok := mgr.Get("alabaster")
	if !ok || alab.Source != SourceBuiltin || alab.Tokens["--dr-bg"] != "#FAF8F4" {
		t.Fatalf("builtin alabaster corrupted: %+v", alab)
	}

	// Test Watch
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var changes atomic.Int32
	if err := mgr.Watch(ctx, func() {
		changes.Add(1)
	}); err != nil {
		t.Fatalf("Watch() error = %v", err)
	}

	tomlTheme := `
version = 1
id = "solarized"
name = "Solarized"
dark = false
[tokens]
"--dr-bg" = "#FDF6E3"
`
	if err := os.WriteFile(filepath.Join(dir, "solarized.toml"), []byte(tomlTheme), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if changes.Load() > 0 {
			if _, ok := mgr.Get("solarized"); ok {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("Watch did not reload solarized.toml within timeout (changes=%d)", changes.Load())
}

func TestThemesDir(t *testing.T) {
	d, err := ThemesDir()
	if err != nil {
		t.Fatalf("ThemesDir() error = %v", err)
	}
	if !strings.HasSuffix(d, filepath.Join("downright", "themes")) {
		t.Fatalf("ThemesDir() = %q", d)
	}
}

func TestParseHexRGB(t *testing.T) {
	r, g, b, err := ParseHexRGB("#18181B")
	if err != nil || r != 24 || g != 24 || b != 27 {
		t.Fatalf("ParseHexRGB(#18181B) = (%d,%d,%d,%v), want (24,24,27,nil)", r, g, b, err)
	}
	r, g, b, err = ParseHexRGB(" #fff ")
	if err != nil || r != 255 || g != 255 || b != 255 {
		t.Fatalf("ParseHexRGB(#fff) = (%d,%d,%d,%v), want (255,255,255,nil)", r, g, b, err)
	}
	for _, bad := range []string{"", "#12", "#GGGGGG", "rgb(0,0,0)"} {
		if _, _, _, err := ParseHexRGB(bad); err == nil {
			t.Fatalf("ParseHexRGB(%q) expected error", bad)
		}
	}
}
