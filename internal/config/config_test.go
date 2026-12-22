package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Theme != "alabaster" {
		t.Fatalf("Theme = %q, want alabaster", cfg.Theme)
	}
	if cfg.DefaultMode != "viewer" {
		t.Fatalf("DefaultMode = %q, want viewer", cfg.DefaultMode)
	}
	if cfg.ProseFont != "serif" {
		t.Fatalf("ProseFont = %q, want serif", cfg.ProseFont)
	}
	if cfg.ViewerWidth != "static" || cfg.ViewerMaxWidth != 700 {
		t.Fatalf("Viewer = (%q, %d), want (static, 700)", cfg.ViewerWidth, cfg.ViewerMaxWidth)
	}
	if cfg.EditorWidth != "static" || cfg.EditorMaxWidth != 780 {
		t.Fatalf("Editor = (%q, %d), want (static, 780)", cfg.EditorWidth, cfg.EditorMaxWidth)
	}
	if !cfg.Frontmatter || !cfg.Callouts || !cfg.Math || !cfg.Mermaid {
		t.Fatalf("expected markdown extensions enabled by default: %+v", cfg)
	}
	if cfg.RawHTML != "escaped" {
		t.Fatalf("RawHTML = %q, want escaped", cfg.RawHTML)
	}
	if cfg.RemoteImages {
		t.Fatalf("RemoteImages should default to false")
	}
	if !cfg.ScrollSync || !cfg.ScrollAcceleration || !cfg.LineNumbers || !cfg.LineWrap || !cfg.AutoCheckUpdates {
		t.Fatalf("expected editor/update booleans true by default: %+v", cfg)
	}
	if cfg.FontScale != 100 {
		t.Fatalf("FontScale = %d, want 100", cfg.FontScale)
	}
	if cfg.AutoSave {
		t.Fatalf("AutoSave should default to false")
	}
}

func TestClamp(t *testing.T) {
	in := Config{
		Theme:          "   ",
		DefaultMode:    "unknown",
		ProseFont:      "comic",
		ViewerWidth:    "wide",
		ViewerMaxWidth: 100,
		EditorWidth:    "narrow",
		EditorMaxWidth: 5000,
		RawHTML:        "unsafe",
		FontScale:      200,
	}
	got := Clamp(in)
	if got.Theme != "alabaster" {
		t.Errorf("Theme = %q, want alabaster", got.Theme)
	}
	if got.DefaultMode != "viewer" {
		t.Errorf("DefaultMode = %q, want viewer", got.DefaultMode)
	}
	if got.ProseFont != "serif" {
		t.Errorf("ProseFont = %q, want serif", got.ProseFont)
	}
	if got.ViewerWidth != "static" {
		t.Errorf("ViewerWidth = %q, want static", got.ViewerWidth)
	}
	if got.ViewerMaxWidth != 540 {
		t.Errorf("ViewerMaxWidth = %d, want 540", got.ViewerMaxWidth)
	}
	if got.EditorWidth != "static" {
		t.Errorf("EditorWidth = %q, want static", got.EditorWidth)
	}
	if got.EditorMaxWidth != 1200 {
		t.Errorf("EditorMaxWidth = %d, want 1200", got.EditorMaxWidth)
	}
	if got.RawHTML != "escaped" {
		t.Errorf("RawHTML = %q, want escaped", got.RawHTML)
	}
	if got.FontScale != 130 {
		t.Errorf("FontScale = %d, want 130", got.FontScale)
	}

	// Lower bounds & upper bounds
	in2 := Config{
		Theme:          "charcoal",
		DefaultMode:    "split",
		ProseFont:      "sans",
		ViewerWidth:    "fluid",
		ViewerMaxWidth: 9999,
		EditorWidth:    "fluid",
		EditorMaxWidth: 10,
		RawHTML:        "sanitized",
		FontScale:      10,
	}
	got2 := Clamp(in2)
	if got2.Theme != "charcoal" || got2.DefaultMode != "split" || got2.ProseFont != "sans" ||
		got2.ViewerWidth != "fluid" || got2.EditorWidth != "fluid" || got2.RawHTML != "sanitized" {
		t.Errorf("valid enum values altered: %+v", got2)
	}
	if got2.ViewerMaxWidth != 1060 || got2.EditorMaxWidth != 560 || got2.FontScale != 85 {
		t.Errorf("bounds failed: %+v", got2)
	}
}

func TestAutoCheckUpdatesDefaultAndDisable(t *testing.T) {
	if cfg := Default(); !cfg.AutoCheckUpdates {
		t.Fatal("AutoCheckUpdates must default to true")
	}

	dir := t.TempDir()
	partialPath := filepath.Join(dir, "partial.toml")
	if err := os.WriteFile(partialPath, []byte("theme = \"sepia\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(partialPath)
	if err != nil {
		t.Fatalf("Load(partial) error = %v", err)
	}
	if !cfg.AutoCheckUpdates {
		t.Fatal("omitted autoCheckUpdates must retain the enabled-by-default true value")
	}

	disabledPath := filepath.Join(dir, "disabled.toml")
	if err := os.WriteFile(disabledPath, []byte("autoCheckUpdates = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	disabled, err := Load(disabledPath)
	if err != nil {
		t.Fatalf("Load(disabled) error = %v", err)
	}
	if disabled.AutoCheckUpdates {
		t.Fatal("explicit autoCheckUpdates = false must disable automatic update checks")
	}

	roundTripPath := filepath.Join(dir, "roundtrip", "config.toml")
	want := Default()
	want.AutoCheckUpdates = false
	if err := Save(roundTripPath, want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(roundTripPath)
	if err != nil {
		t.Fatalf("Load(roundtrip) error = %v", err)
	}
	if got.AutoCheckUpdates {
		t.Fatal("disabled AutoCheckUpdates must survive Save/Load round-trip")
	}
}

func TestScrollAccelerationDefaultAndDisable(t *testing.T) {
	if cfg := Default(); !cfg.ScrollAcceleration {
		t.Fatal("ScrollAcceleration must default to true")
	}

	dir := t.TempDir()
	partialPath := filepath.Join(dir, "partial.toml")
	if err := os.WriteFile(partialPath, []byte("theme = \"sepia\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(partialPath)
	if err != nil {
		t.Fatalf("Load(partial) error = %v", err)
	}
	if !cfg.ScrollAcceleration {
		t.Fatal("omitted scrollAcceleration must retain the enabled-by-default true value")
	}

	disabledPath := filepath.Join(dir, "disabled.toml")
	if err := os.WriteFile(disabledPath, []byte("scrollAcceleration = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	disabled, err := Load(disabledPath)
	if err != nil {
		t.Fatalf("Load(disabled) error = %v", err)
	}
	if disabled.ScrollAcceleration {
		t.Fatal("explicit scrollAcceleration = false must disable scroll acceleration")
	}

	roundTripPath := filepath.Join(dir, "roundtrip", "config.toml")
	want := Default()
	want.ScrollAcceleration = false
	if err := Save(roundTripPath, want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, err := Load(roundTripPath)
	if err != nil {
		t.Fatalf("Load(roundtrip) error = %v", err)
	}
	if got.ScrollAcceleration {
		t.Fatal("disabled ScrollAcceleration must survive Save/Load round-trip")
	}

	themeTS, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "theme.ts"))
	if err != nil {
		t.Fatalf("read frontend theme.ts: %v", err)
	}
	if !strings.Contains(string(themeTS), "scrollAcceleration: true") {
		t.Fatal("frontend DEFAULT_SETTINGS.scrollAcceleration must match Go default true")
	}

	settingsSvelte, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "components", "SettingsSheet.svelte"))
	if err != nil {
		t.Fatalf("read SettingsSheet.svelte: %v", err)
	}
	if !strings.Contains(string(settingsSvelte), "id=\"set-scroll-acceleration\"") {
		t.Fatal("SettingsSheet.svelte missing scroll acceleration toggle id=\"set-scroll-acceleration\"")
	}
}

func TestFrontendDefaultsAndCopyAlignWithAutoChecksDefault(t *testing.T) {
	themeTS, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "theme.ts"))
	if err != nil {
		t.Fatalf("read frontend theme.ts: %v", err)
	}
	if !strings.Contains(string(themeTS), "autoCheckUpdates: true") {
		t.Fatal("frontend DEFAULT_SETTINGS.autoCheckUpdates must match Go default true")
	}
	if strings.Contains(string(themeTS), "autoCheckUpdates: false") {
		t.Fatal("frontend must not default autoCheckUpdates to false")
	}

	settingsSvelte, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "components", "SettingsSheet.svelte"))
	if err != nil {
		t.Fatalf("read SettingsSheet.svelte: %v", err)
	}
	settingsCopy := string(settingsSvelte)
	for _, want := range []string{
		"On by default",
		"Automatic Update Checks",
		"id=\"set-auto-updates\"",
		"turn off anytime with this toggle",
	} {
		if !strings.Contains(settingsCopy, want) {
			t.Fatalf("SettingsSheet.svelte missing auto-update disclosure %q", want)
		}
	}
	if strings.Contains(settingsCopy, "(opt-in") || strings.Contains(settingsCopy, "100% offline") {
		t.Fatal("SettingsSheet.svelte must not claim update checks are opt-in or the app is 100% offline")
	}
}

func TestConfigPath(t *testing.T) {
	p, err := ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath() error = %v", err)
	}
	if !strings.HasSuffix(p, filepath.Join("downright", "config.toml")) {
		t.Fatalf("ConfigPath() = %q, expected suffix downright/config.toml", p)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing", "config.toml")
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load(missing) error = %v", err)
	}
	if cfg != Default() {
		t.Fatalf("Load(missing) = %+v, want %+v", cfg, Default())
	}
}

func TestLoadPartialAndMalformed(t *testing.T) {
	dir := t.TempDir()
	partialPath := filepath.Join(dir, "partial.toml")
	if err := os.WriteFile(partialPath, []byte("theme = \"sepia\"\nfontScale = 120\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(partialPath)
	if err != nil {
		t.Fatalf("Load(partial) error = %v", err)
	}
	if cfg.Theme != "sepia" || cfg.FontScale != 120 {
		t.Fatalf("partial values not applied: %+v", cfg)
	}
	if !cfg.Frontmatter || cfg.ViewerMaxWidth != 700 || cfg.RawHTML != "escaped" || cfg.AutoSave {
		t.Fatalf("omitted fields did not retain defaults: %+v", cfg)
	}

	badPath := filepath.Join(dir, "bad.toml")
	if err := os.WriteFile(badPath, []byte("theme = [unclosed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(badPath); err == nil {
		t.Fatalf("expected error on malformed TOML")
	}
}

func TestSaveAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "config.toml")

	want := Default()
	want.Theme = "charcoal"
	want.DefaultMode = "editor"
	want.ProseFont = "sans"
	want.ViewerMaxWidth = 9000 // clamped to 1060
	want.RawHTML = "sanitized"
	want.RemoteImages = true
	want.AutoSave = true
	want.FontScale = 115

	if err := Save(path, want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	wantClamped := Clamp(want)
	if got != wantClamped {
		t.Fatalf("round-trip mismatch:\n got: %+v\nwant: %+v", got, wantClamped)
	}

	// Ensure no stray temp files remain
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.toml" {
		t.Fatalf("unexpected files in config dir: %v", entries)
	}
}
