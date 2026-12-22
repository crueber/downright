// Package config manages user configuration persistence, defaults, and bounds clamping for Downright.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
)

const (
	// MinViewerMaxWidth is the minimum allowed viewer prose column width in pixels.
	MinViewerMaxWidth = 540
	// MaxViewerMaxWidth is the maximum allowed viewer prose column width in pixels.
	MaxViewerMaxWidth = 1060
	// DefaultViewerMaxWidth is the default viewer prose column width in pixels.
	DefaultViewerMaxWidth = 700

	// MinEditorMaxWidth is the minimum allowed editor column width in pixels.
	MinEditorMaxWidth = 560
	// MaxEditorMaxWidth is the maximum allowed editor column width in pixels.
	MaxEditorMaxWidth = 1200
	// DefaultEditorMaxWidth is the default editor column width in pixels.
	DefaultEditorMaxWidth = 780

	// MinFontScale is the minimum allowed UI/prose font scale percentage.
	MinFontScale = 85
	// MaxFontScale is the maximum allowed UI/prose font scale percentage.
	MaxFontScale = 130
	// DefaultFontScale is the default UI/prose font scale percentage.
	DefaultFontScale = 100
)

// Config holds persisted Downright application preferences.
type Config struct {
	Theme              string `toml:"theme" json:"theme"`                           // default "alabaster"
	DefaultMode        string `toml:"defaultMode" json:"defaultMode"`               // "viewer"|"split"|"editor"
	ProseFont          string `toml:"proseFont" json:"proseFont"`                   // "serif"|"sans"
	ViewerWidth        string `toml:"viewerWidth" json:"viewerWidth"`               // "static"|"fluid"
	ViewerMaxWidth     int    `toml:"viewerMaxWidth" json:"viewerMaxWidth"`         // 540..1060 (default 700)
	EditorWidth        string `toml:"editorWidth" json:"editorWidth"`               // "static"|"fluid"
	EditorMaxWidth     int    `toml:"editorMaxWidth" json:"editorMaxWidth"`         // 560..1200 (default 780)
	Frontmatter        bool   `toml:"frontmatter" json:"frontmatter"`               // true
	Callouts           bool   `toml:"callouts" json:"callouts"`                     // true
	Math               bool   `toml:"math" json:"math"`                             // true
	Mermaid            bool   `toml:"mermaid" json:"mermaid"`                       // true
	RawHTML            string `toml:"rawHtml" json:"rawHtml"`                       // "escaped"|"sanitized" (default "escaped")
	RemoteImages       bool   `toml:"remoteImages" json:"remoteImages"`             // false
	ScrollSync         bool   `toml:"scrollSync" json:"scrollSync"`                 // true
	ScrollAcceleration bool   `toml:"scrollAcceleration" json:"scrollAcceleration"` // true
	LineNumbers        bool   `toml:"lineNumbers" json:"lineNumbers"`               // true
	LineWrap           bool   `toml:"lineWrap" json:"lineWrap"`                     // true
	FontScale          int    `toml:"fontScale" json:"fontScale"`                   // 85..130 (default 100)
	AutoCheckUpdates   bool   `toml:"autoCheckUpdates" json:"autoCheckUpdates"`     // true
	AutoSave           bool   `toml:"autoSave" json:"autoSave"`                     // false (debounced 30s + save on switch)
}

// Default returns a Config populated with Downright's safe default values.
func Default() Config {
	return Config{
		Theme:              "alabaster",
		DefaultMode:        "viewer",
		ProseFont:          "serif",
		ViewerWidth:        "static",
		ViewerMaxWidth:     DefaultViewerMaxWidth,
		EditorWidth:        "static",
		EditorMaxWidth:     DefaultEditorMaxWidth,
		Frontmatter:        true,
		Callouts:           true,
		Math:               true,
		Mermaid:            true,
		RawHTML:            "escaped",
		RemoteImages:       false,
		ScrollSync:         true,
		ScrollAcceleration: true,
		LineNumbers:        true,
		LineWrap:           true,
		FontScale:          DefaultFontScale,
		AutoCheckUpdates:   true,
		AutoSave:           false,
	}
}

// Clamp validates and normalizes enum fields and numeric bounds on cfg.
func Clamp(cfg Config) Config {
	cfg.Theme = strings.TrimSpace(cfg.Theme)
	if cfg.Theme == "" {
		cfg.Theme = "alabaster"
	}

	switch cfg.DefaultMode {
	case "viewer", "split", "editor":
	default:
		cfg.DefaultMode = "viewer"
	}

	switch cfg.ProseFont {
	case "serif", "sans":
	default:
		cfg.ProseFont = "serif"
	}

	switch cfg.ViewerWidth {
	case "static", "fluid":
	default:
		cfg.ViewerWidth = "static"
	}

	cfg.ViewerMaxWidth = clampInt(cfg.ViewerMaxWidth, MinViewerMaxWidth, MaxViewerMaxWidth)

	switch cfg.EditorWidth {
	case "static", "fluid":
	default:
		cfg.EditorWidth = "static"
	}

	cfg.EditorMaxWidth = clampInt(cfg.EditorMaxWidth, MinEditorMaxWidth, MaxEditorMaxWidth)

	switch cfg.RawHTML {
	case "escaped", "sanitized":
	default:
		cfg.RawHTML = "escaped"
	}

	cfg.FontScale = clampInt(cfg.FontScale, MinFontScale, MaxFontScale)

	return cfg
}

func clampInt(v, minVal, maxVal int) int {
	if v < minVal {
		return minVal
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

// ConfigPath returns the platform-standard path to the user's Downright config file.
func ConfigPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "downright", "config.toml"), nil
}

// Load reads TOML configuration from path. If the file does not exist, Default()
// is returned with a nil error. Missing keys inherit defaults and all values are clamped.
func Load(path string) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config %q: %w", path, err)
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return Default(), fmt.Errorf("decode config %q: %w", path, err)
	}
	return Clamp(cfg), nil
}

// Save atomically writes cfg as TOML to path using a sibling temporary file, Sync, and Rename.
func Save(path string, cfg Config) error {
	clamped := Clamp(cfg)
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(clamped); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".config-*.toml.tmp")
	if err != nil {
		return fmt.Errorf("create temp config file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp config file: %w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp config file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp config file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp config file: %w", err)
	}
	cleanup = false
	return nil
}
