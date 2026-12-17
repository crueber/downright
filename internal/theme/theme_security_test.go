package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeTokenValueRejectsBreakoutsAndExternalLoads(t *testing.T) {
	safe := []string{
		"#FAF8F4",
		"rgba(140, 59, 43, 0.10)",
		"0 12px 36px rgba(28, 27, 24, 0.10), 0 2px 8px rgba(28, 27, 24, 0.05)",
		"rebeccapurple",
	}
	for _, v := range safe {
		if got := SanitizeTokenValue(v); got != v {
			t.Errorf("SanitizeTokenValue(%q) = %q, want unchanged", v, got)
		}
	}

	unsafe := []string{
		"",
		"red; background: url(https://evil.test/x.png)",
		"</style><script>alert(1)</script>",
		`red; color: expression(alert(1))`,
		`url("javascript:alert(1)")`,
		`\75rl(https://evil.test/x.png)`,
		"red\n}body{background:red}",
		"rgb(0,0,0) /* comment */",
		"@import url(https://evil.test/x.css)",
		`red" onload="alert(1)`,
		"var(--some-other-token)",
		"calc(1px + 2px)",
		strings.Repeat("a", maxTokenValueBytes+1),
	}
	for _, v := range unsafe {
		if got := SanitizeTokenValue(v); got != "" {
			t.Errorf("SanitizeTokenValue(%q) = %q, want rejected", v, got)
		}
	}
}

func TestUserThemeTokensAreAllowlistedAndSanitized(t *testing.T) {
	dir := t.TempDir()
	themeJSON := `{
  "schema_version": 1,
  "id": "hostile-user-theme",
  "name": "Hostile",
  "dark": false,
  "tokens": {
    "--dr-bg": "#102030",
    "--dr-accent": "</style><script>alert(1)</script>",
    "--dr-text": "url(https://evil.test/leak.png)",
    "--dr-border": "red; } body { background: url(https://evil.test/x) }",
    "--dr-note": "green",
    "--evil-key": "1; } body { display: none }",
    "--dr-unknown": "rgba(0, 0, 0, 1)"
  },
  "customCss": "@import url(https://evil.test/x.css); .dr-prose { line-height: 1.7; }"
}`
	if err := os.WriteFile(filepath.Join(dir, "hostile.json"), []byte(themeJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(dir)
	got, ok := mgr.Get("hostile-user-theme")
	if !ok {
		t.Fatal("expected sanitized user theme to load")
	}
	if got.Version != CurrentVersion || got.SchemaVersion != CurrentVersion {
		t.Fatalf("versions = (%d, %d), want (%d, %d)", got.Version, got.SchemaVersion, CurrentVersion, CurrentVersion)
	}
	if got.Tokens["--dr-bg"] != "#102030" || got.Tokens["--dr-note"] != "green" {
		t.Fatalf("safe tokens were not preserved: %+v", got.Tokens)
	}
	if got.Tokens["--dr-accent"] != builtinThemes[0].Tokens["--dr-accent"] {
		t.Fatalf("unsafe --dr-accent was not replaced by baseline: %q", got.Tokens["--dr-accent"])
	}
	if got.Tokens["--dr-text"] != builtinThemes[0].Tokens["--dr-text"] {
		t.Fatalf("unsafe --dr-text was not replaced by baseline: %q", got.Tokens["--dr-text"])
	}
	if got.Tokens["--dr-border"] != builtinThemes[0].Tokens["--dr-border"] {
		t.Fatalf("unsafe --dr-border was not replaced by baseline: %q", got.Tokens["--dr-border"])
	}
	for _, key := range []string{"--evil-key", "--dr-unknown"} {
		if _, exists := got.Tokens[key]; exists {
			t.Errorf("unknown token key %q survived user theme loading", key)
		}
	}
	for k, v := range got.Tokens {
		if !IsSemanticTokenKey(k) {
			t.Errorf("non-semantic key %q in loaded tokens", k)
		}
		if SanitizeTokenValue(v) == "" {
			t.Errorf("unsafe value for %q in loaded tokens: %q", k, v)
		}
	}
	if strings.Contains(strings.ToLower(got.CustomCSS), "evil.test") || strings.Contains(got.CustomCSS, "@import") {
		t.Fatalf("custom CSS not sanitized: %q", got.CustomCSS)
	}
	if !strings.Contains(got.CustomCSS, "line-height: 1.7") {
		t.Fatalf("safe custom CSS dropped: %q", got.CustomCSS)
	}
}

func TestUserThemeSchemaVersionContract(t *testing.T) {
	writeTheme := func(t *testing.T, dir, name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("documented schema_version accepted", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "doc.json", `{"schema_version":1,"id":"doc-version","tokens":{"--dr-bg":"#112233"}}`)
		mgr := NewManager(dir)
		got, ok := mgr.Get("doc-version")
		if !ok || got.SchemaVersion != 1 || got.Tokens["--dr-bg"] != "#112233" {
			t.Fatalf("schema_version theme not loaded correctly: ok=%v theme=%+v", ok, got)
		}
	})

	t.Run("legacy version alias accepted", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "legacy.json", `{"version":1,"id":"legacy-version","tokens":{"--dr-bg":"#112233"}}`)
		mgr := NewManager(dir)
		got, ok := mgr.Get("legacy-version")
		if !ok || got.SchemaVersion != 1 || got.Version != 1 {
			t.Fatalf("legacy version theme not loaded correctly: ok=%v theme=%+v", ok, got)
		}
	})

	t.Run("missing version defaults to v1", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "default.json", `{"id":"unversioned","tokens":{"--dr-bg":"#112233"}}`)
		mgr := NewManager(dir)
		if got, ok := mgr.Get("unversioned"); !ok || got.SchemaVersion != 1 {
			t.Fatalf("unversioned theme not defaulted to v1: ok=%v theme=%+v", ok, got)
		}
	})

	t.Run("unsupported future version rejected", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "future.json", `{"schema_version":2,"id":"future-theme"}`)
		mgr := NewManager(dir)
		if _, ok := mgr.Get("future-theme"); ok {
			t.Fatal("theme with unsupported schema_version loaded")
		}
	})

	t.Run("conflicting version fields rejected", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "conflict.json", `{"version":1,"schema_version":2,"id":"conflict-theme"}`)
		mgr := NewManager(dir)
		if _, ok := mgr.Get("conflict-theme"); ok {
			t.Fatal("theme with conflicting version fields loaded")
		}
	})

	t.Run("toml schema_version accepted", func(t *testing.T) {
		dir := t.TempDir()
		writeTheme(t, dir, "doc.toml", "schema_version = 1\nid = \"toml-schema\"\n[tokens]\n\"--dr-bg\" = \"#112233\"\n")
		mgr := NewManager(dir)
		got, ok := mgr.Get("toml-schema")
		if !ok || got.SchemaVersion != 1 || got.Version != 1 {
			t.Fatalf("toml schema_version theme not loaded correctly: ok=%v theme=%+v", ok, got)
		}
	})
}

func TestBuiltinThemesCoverSemanticTokens(t *testing.T) {
	mgr := NewManager("")
	for _, th := range mgr.List() {
		if th.SchemaVersion != CurrentVersion {
			t.Errorf("%s SchemaVersion = %d, want %d", th.ID, th.SchemaVersion, CurrentVersion)
		}
		for _, key := range SemanticTokenKeys {
			v := th.Tokens[key]
			if v == "" {
				t.Errorf("%s missing token %q", th.ID, key)
				continue
			}
			if SanitizeTokenValue(v) != v {
				t.Errorf("%s token %q has value rejected by sanitizer: %q", th.ID, key, v)
			}
		}
		for key := range th.Tokens {
			if !IsSemanticTokenKey(key) {
				t.Errorf("%s has token %q outside SemanticTokenKeys", th.ID, key)
			}
		}
	}
}

func TestSanitizeCustomCSSBlocksEscapesSVGAndImageSet(t *testing.T) {
	hostile := strings.Join([]string{
		`\3c/style><script>alert(1)</script>`,
		`body { background: u\
rl("https://evil.test/track.png"); }`,
		`div { background-image: url("data:image/svg+xml;base64,PHN2Zz4="); }`,
		`p { background-image: image-set("https://evil.test/a.png" 1x, url(https://evil.test/b.png) 2x); }`,
		`span { background-image: -webkit-image-set(url("data:image/png;base64,AAAA") 1x); }`,
	}, "\n")

	out := SanitizeCustomCSS(hostile)
	lower := strings.ToLower(out)
	if strings.Contains(lower, "</style") {
		t.Fatalf("escaped </style survived sanitization: %s", out)
	}
	if strings.Contains(lower, "evil.test") {
		t.Fatalf("external CSS URL or image-set survived: %s", out)
	}
	if strings.Contains(lower, "data:image/svg+xml") {
		t.Fatalf("SVG data URI survived custom CSS sanitization: %s", out)
	}
	if !strings.Contains(lower, "data:image/png;base64,aaaa") {
		t.Fatalf("safe raster image-set dropped unexpectedly: %s", out)
	}
}

func TestManagerReloadClearsErrorOnceFixed(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "custom.json")
	if err := os.WriteFile(broken, []byte("{broken json"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(dir)
	if mgr.LastError() == nil {
		t.Fatal("expected LastError to be populated for broken theme JSON")
	}

	if err := os.WriteFile(broken, []byte(`{"schema_version":1,"id":"fixed","tokens":{"--dr-bg":"#112233"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Reload(); err != nil {
		t.Fatalf("Reload failed after fixing theme: %v", err)
	}
	if err := mgr.LastError(); err != nil {
		t.Fatalf("expected LastError to clear after clean Reload, got %v", err)
	}
}
