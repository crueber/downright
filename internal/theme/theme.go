// Package theme provides Downright's WCAG 2.2 AA built-in themes, custom user theme loading,
// CSS sanitization, filesystem watching, and contrast calculation utilities.
package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/fsnotify/fsnotify"
)

const (
	// SourceBuiltin identifies themes embedded in Downright.
	SourceBuiltin = "builtin"
	// SourceUser identifies themes loaded from the user themes directory.
	SourceUser = "user"
	// CurrentVersion is the schema version for Downright themes.
	CurrentVersion = 1
)

// Theme defines a complete Downright color palette and optional sanitized CSS overrides.
// SchemaVersion is the documented v1 schema field; Version is retained as a legacy alias.
type Theme struct {
	Version       int               `json:"version" toml:"version"`
	SchemaVersion int               `json:"schema_version,omitempty" toml:"schema_version,omitempty"`
	ID            string            `json:"id" toml:"id"`
	Name          string            `json:"name" toml:"name"`
	Short         string            `json:"short" toml:"short"`
	Dark          bool              `json:"dark" toml:"dark"`
	Tokens        map[string]string `json:"tokens" toml:"tokens"`
	CustomCSS     string            `json:"customCss" toml:"customCss"`
	Source        string            `json:"source" toml:"-"`
}

// SemanticTokenKeys lists every CSS custom property expected by the Downright UI.
var SemanticTokenKeys = []string{
	"--dr-bg",
	"--dr-surface",
	"--dr-surface-2",
	"--dr-surface-elevated",
	"--dr-text",
	"--dr-muted",
	"--dr-subtle",
	"--dr-border",
	"--dr-border-subtle",
	"--dr-accent",
	"--dr-accent-ink",
	"--dr-accent-soft",
	"--dr-code-bg",
	"--dr-shadow",
	"--dr-backdrop",
	"--dr-lightbox-bg",
	"--dr-note",
	"--dr-note-bg",
	"--dr-tip",
	"--dr-tip-bg",
	"--dr-important",
	"--dr-important-bg",
	"--dr-warning",
	"--dr-warning-bg",
	"--dr-caution",
	"--dr-caution-bg",
	"--dr-find-bg",
	"--dr-find-ink",
	"--dr-find-active-bg",
	"--dr-find-active-ink",
	"--tok-kw",
	"--tok-str",
	"--tok-num",
	"--tok-cm",
	"--tok-type",
	"--tok-add",
	"--tok-del",
}

var semanticTokenKeySet = func() map[string]struct{} {
	set := make(map[string]struct{}, len(SemanticTokenKeys))
	for _, key := range SemanticTokenKeys {
		set[key] = struct{}{}
	}
	return set
}()

// IsSemanticTokenKey reports whether key is one of the allowlisted Downright theme tokens.
func IsSemanticTokenKey(key string) bool {
	_, ok := semanticTokenKeySet[key]
	return ok
}

const maxTokenValueBytes = 256

// reSafeTokenValue restricts token values to plain CSS color/length/function syntax.
// It excludes quotes, escapes, semicolons, braces, angle brackets, at-rules, colons,
// and other characters that could break out of a declaration or load external resources.
var reSafeTokenValue = regexp.MustCompile(`^[A-Za-z0-9#%.,() +\-/]+$`)

// SanitizeTokenValue returns a strict-safe CSS token value, or "" if the raw value is
// unsafe and should be rejected (callers fall back to the built-in token value).
func SanitizeTokenValue(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || len(v) > maxTokenValueBytes {
		return ""
	}
	if !reSafeTokenValue.MatchString(v) {
		return ""
	}
	lower := strings.ToLower(v)
	for _, forbidden := range []string{"url(", "expression(", "javascript", "vbscript", "data:", "@import", "var(", "calc("} {
		if strings.Contains(lower, forbidden) {
			return ""
		}
	}
	return v
}

var builtinThemes = []Theme{
	{
		Version: CurrentVersion,
		ID:      "alabaster",
		Name:    "Alabaster",
		Short:   "Alabaster",
		Dark:    false,
		Source:  SourceBuiltin,
		Tokens: map[string]string{
			"--dr-bg":               "#FAF8F4",
			"--dr-surface":          "#FAF8F4",
			"--dr-surface-2":        "#F1EDE4",
			"--dr-surface-elevated": "#FFFDF9",
			"--dr-text":             "#1C1B18",
			"--dr-muted":            "#59564E",
			"--dr-subtle":           "#706C63",
			"--dr-border":           "#DDD7CB",
			"--dr-border-subtle":    "#EAE5DA",
			"--dr-accent":           "#8C3B2B",
			"--dr-accent-ink":       "#FFFFFF",
			"--dr-accent-soft":      "rgba(140, 59, 43, 0.10)",
			"--dr-code-bg":          "#F3EFE6",
			"--dr-shadow":           "0 12px 36px rgba(28, 27, 24, 0.10), 0 2px 8px rgba(28, 27, 24, 0.05)",
			"--dr-backdrop":         "rgba(28, 27, 24, 0.28)",
			"--dr-lightbox-bg":      "rgba(24, 22, 19, 0.84)",
			"--dr-note":             "#2B5B84",
			"--dr-note-bg":          "rgba(43, 91, 132, 0.06)",
			"--dr-tip":              "#2A6F4E",
			"--dr-tip-bg":           "rgba(42, 111, 78, 0.06)",
			"--dr-important":        "#6B3FA0",
			"--dr-important-bg":     "rgba(107, 63, 160, 0.06)",
			"--dr-warning":          "#92540A",
			"--dr-warning-bg":       "rgba(146, 84, 10, 0.07)",
			"--dr-caution":          "#A62626",
			"--dr-caution-bg":       "rgba(166, 38, 38, 0.07)",
			"--dr-find-bg":          "#FDE68A",
			"--dr-find-ink":         "#1C1B18",
			"--dr-find-active-bg":   "#8C3B2B",
			"--dr-find-active-ink":  "#FFFFFF",
			"--tok-kw":              "#8C3B2B",
			"--tok-str":             "#2A6F4E",
			"--tok-num":             "#7C4D12",
			"--tok-cm":              "#6E6A61",
			"--tok-type":            "#2B5B84",
			"--tok-add":             "#1E6B3A",
			"--tok-del":             "#A62626",
		},
	},
	{
		Version: CurrentVersion,
		ID:      "charcoal",
		Name:    "Charcoal",
		Short:   "Charcoal",
		Dark:    true,
		Source:  SourceBuiltin,
		Tokens: map[string]string{
			"--dr-bg":               "#18181B",
			"--dr-surface":          "#18181B",
			"--dr-surface-2":        "#232328",
			"--dr-surface-elevated": "#202025",
			"--dr-text":             "#EBEAE4",
			"--dr-muted":            "#A5A39B",
			"--dr-subtle":           "#8B8980",
			"--dr-border":           "#34343B",
			"--dr-border-subtle":    "#27272D",
			"--dr-accent":           "#E07A5F",
			"--dr-accent-ink":       "#18181B",
			"--dr-accent-soft":      "rgba(224, 122, 95, 0.14)",
			"--dr-code-bg":          "#202026",
			"--dr-shadow":           "0 14px 40px rgba(0, 0, 0, 0.45), 0 2px 10px rgba(0, 0, 0, 0.30)",
			"--dr-backdrop":         "rgba(0, 0, 0, 0.55)",
			"--dr-lightbox-bg":      "rgba(10, 10, 12, 0.88)",
			"--dr-note":             "#7CB4E8",
			"--dr-note-bg":          "rgba(124, 180, 232, 0.09)",
			"--dr-tip":              "#6FD1A1",
			"--dr-tip-bg":           "rgba(111, 209, 161, 0.09)",
			"--dr-important":        "#C29DF0",
			"--dr-important-bg":     "rgba(194, 157, 240, 0.09)",
			"--dr-warning":          "#E5A952",
			"--dr-warning-bg":       "rgba(229, 169, 82, 0.10)",
			"--dr-caution":          "#F08080",
			"--dr-caution-bg":       "rgba(240, 128, 128, 0.10)",
			"--dr-find-bg":          "#6B4F10",
			"--dr-find-ink":         "#FAF8F4",
			"--dr-find-active-bg":   "#E07A5F",
			"--dr-find-active-ink":  "#18181B",
			"--tok-kw":              "#E07A5F",
			"--tok-str":             "#8CD19D",
			"--tok-num":             "#E5B567",
			"--tok-cm":              "#8D8B84",
			"--tok-type":            "#7CB4E8",
			"--tok-add":             "#7CD992",
			"--tok-del":             "#F28B82",
		},
	},
	{
		Version: CurrentVersion,
		ID:      "sepia",
		Name:    "Sepia",
		Short:   "Sepia",
		Dark:    false,
		Source:  SourceBuiltin,
		Tokens: map[string]string{
			"--dr-bg":               "#F4ECD8",
			"--dr-surface":          "#F4ECD8",
			"--dr-surface-2":        "#E8DEC4",
			"--dr-surface-elevated": "#FAF3E3",
			"--dr-text":             "#2D241C",
			"--dr-muted":            "#655544",
			"--dr-subtle":           "#786653",
			"--dr-border":           "#D4C6AA",
			"--dr-border-subtle":    "#E3D7BE",
			"--dr-accent":           "#8B4513",
			"--dr-accent-ink":       "#FAF3E3",
			"--dr-accent-soft":      "rgba(139, 69, 19, 0.10)",
			"--dr-code-bg":          "#EAE0C8",
			"--dr-shadow":           "0 12px 36px rgba(45, 36, 28, 0.14), 0 2px 8px rgba(45, 36, 28, 0.06)",
			"--dr-backdrop":         "rgba(45, 36, 28, 0.34)",
			"--dr-lightbox-bg":      "rgba(34, 26, 18, 0.86)",
			"--dr-note":             "#2A527A",
			"--dr-note-bg":          "rgba(42, 82, 122, 0.07)",
			"--dr-tip":              "#286244",
			"--dr-tip-bg":           "rgba(40, 98, 68, 0.07)",
			"--dr-important":        "#5F398C",
			"--dr-important-bg":     "rgba(95, 57, 140, 0.07)",
			"--dr-warning":          "#8A4D09",
			"--dr-warning-bg":       "rgba(138, 77, 9, 0.08)",
			"--dr-caution":          "#9B2226",
			"--dr-caution-bg":       "rgba(155, 34, 38, 0.08)",
			"--dr-find-bg":          "#F5D576",
			"--dr-find-ink":         "#2D241C",
			"--dr-find-active-bg":   "#8B4513",
			"--dr-find-active-ink":  "#FAF3E3",
			"--tok-kw":              "#8B4513",
			"--tok-str":             "#286244",
			"--tok-num":             "#784312",
			"--tok-cm":              "#756452",
			"--tok-type":            "#2A527A",
			"--tok-add":             "#21633B",
			"--tok-del":             "#9B2226",
		},
	},
	{
		Version: CurrentVersion,
		ID:      "high-contrast",
		Name:    "High Contrast",
		Short:   "Contrast",
		Dark:    false,
		Source:  SourceBuiltin,
		Tokens: map[string]string{
			"--dr-bg":               "#FFFFFF",
			"--dr-surface":          "#FFFFFF",
			"--dr-surface-2":        "#F0F1F3",
			"--dr-surface-elevated": "#FFFFFF",
			"--dr-text":             "#000000",
			"--dr-muted":            "#2E3440",
			"--dr-subtle":           "#434C5E",
			"--dr-border":           "#6B7280",
			"--dr-border-subtle":    "#D1D5DB",
			"--dr-accent":           "#1D4ED8",
			"--dr-accent-ink":       "#FFFFFF",
			"--dr-accent-soft":      "rgba(29, 78, 216, 0.10)",
			"--dr-code-bg":          "#F3F4F6",
			"--dr-shadow":           "0 12px 32px rgba(0, 0, 0, 0.22)",
			"--dr-backdrop":         "rgba(0, 0, 0, 0.48)",
			"--dr-lightbox-bg":      "rgba(0, 0, 0, 0.90)",
			"--dr-note":             "#1D4ED8",
			"--dr-note-bg":          "#EFF6FF",
			"--dr-tip":              "#047857",
			"--dr-tip-bg":           "#ECFDF5",
			"--dr-important":        "#6D28D9",
			"--dr-important-bg":     "#F5F3FF",
			"--dr-warning":          "#B45309",
			"--dr-warning-bg":       "#FFFBEB",
			"--dr-caution":          "#B91C1C",
			"--dr-caution-bg":       "#FEF2F2",
			"--dr-find-bg":          "#FDE047",
			"--dr-find-ink":         "#000000",
			"--dr-find-active-bg":   "#1D4ED8",
			"--dr-find-active-ink":  "#FFFFFF",
			"--tok-kw":              "#1D4ED8",
			"--tok-str":             "#047857",
			"--tok-num":             "#9A3412",
			"--tok-cm":              "#4B5563",
			"--tok-type":            "#6D28D9",
			"--tok-add":             "#047857",
			"--tok-del":             "#B91C1C",
		},
	},
}

var (
	reCSSComment          = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reCSSLineContinuation = regexp.MustCompile(`\\(?:\r\n|\r|\n)`)
	reCSSHexEscape        = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})\s?`)
	reCSSCharEscape       = regexp.MustCompile(`\\([^\n\r0-9a-fA-F])`)
	reAtImport            = regexp.MustCompile(`(?im)@import\b[^;]*(?:;|$)`)
	reExpression          = regexp.MustCompile(`(?i)\bexpression\s*\(`)
	reBehavior            = regexp.MustCompile(`(?im)(?:-moz-binding|behavior)\s*:[^;]*(?:;|$)`)
	reStyleClose          = regexp.MustCompile(`(?i)</\s*style\b`)
	reCSSURL              = regexp.MustCompile(`(?is)\burl\s*\(\s*([^)]*?)\s*\)`)
	reCSSImageSet         = regexp.MustCompile(`(?i)\b(?:-webkit-)?image-set\s*\(`)
)

// SanitizeCustomCSS strips CSS constructs capable of triggering external network requests,
// legacy script execution, or style-tag breakouts.
func SanitizeCustomCSS(css string) string {
	if strings.TrimSpace(css) == "" {
		return ""
	}
	// Strip comments and decode simple CSS backslash escapes so obfuscated keywords
	// like `\69mport` or `u\72l(https://...)` cannot slip past filters.
	out := reCSSComment.ReplaceAllString(css, "")
	out = decodeCSSSimpleEscapes(out)
	out = reStyleClose.ReplaceAllString(out, "")
	out = reAtImport.ReplaceAllString(out, "/* blocked import */")
	out = reExpression.ReplaceAllString(out, "/* blocked expr */")
	out = reBehavior.ReplaceAllString(out, "/* blocked prop */;")
	out = reCSSURL.ReplaceAllStringFunc(out, func(match string) string {
		sub := reCSSURL.FindStringSubmatch(match)
		if len(sub) < 2 {
			return "none"
		}
		target := strings.TrimSpace(sub[1])
		target = strings.Trim(target, `"'`)
		target = strings.TrimSpace(target)
		if reason := blockedCSSResourceReason(target); reason != "" {
			return reason
		}
		return match
	})
	out = sanitizeCSSImageSets(out)
	return strings.TrimSpace(out)
}

func blockedCSSResourceReason(target string) string {
	lower := strings.ToLower(strings.TrimSpace(target))
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "//") ||
		strings.HasPrefix(lower, "ftp://") ||
		strings.HasPrefix(lower, "ws://") ||
		strings.HasPrefix(lower, "wss://") ||
		strings.HasPrefix(lower, "javascript:") ||
		strings.HasPrefix(lower, "vbscript:") {
		return "none /* blocked external */"
	}
	if strings.HasPrefix(lower, "data:") && !isSafeCSSRasterDataURL(lower) {
		return "none /* blocked data */"
	}
	return ""
}

func isSafeCSSRasterDataURL(lower string) bool {
	for _, prefix := range []string{
		"data:image/png;",
		"data:image/jpeg;",
		"data:image/jpg;",
		"data:image/gif;",
		"data:image/webp;",
		"data:image/avif;",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func sanitizeCSSImageSets(css string) string {
	var b strings.Builder
	pos := 0
	for pos < len(css) {
		loc := reCSSImageSet.FindStringIndex(css[pos:])
		if loc == nil {
			b.WriteString(css[pos:])
			break
		}
		start := pos + loc[0]
		openIdx := pos + loc[1] - 1
		endIdx := findBalancedParenEnd(css, openIdx)
		if endIdx < 0 {
			b.WriteString(css[pos:start])
			b.WriteString("none /* blocked image-set */")
			break
		}
		inner := css[openIdx+1 : endIdx]
		b.WriteString(css[pos:start])
		if imageSetHasBlockedSource(inner) {
			b.WriteString("none /* blocked image-set */")
		} else {
			b.WriteString(css[start : endIdx+1])
		}
		pos = endIdx + 1
	}
	return b.String()
}

func findBalancedParenEnd(s string, openIdx int) int {
	depth := 0
	var quote byte
	for i := openIdx; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func imageSetHasBlockedSource(inner string) bool {
	if strings.Contains(inner, "/* blocked ") {
		return true
	}
	for i := 0; i < len(inner); i++ {
		if inner[i] != '"' && inner[i] != '\'' {
			continue
		}
		q := inner[i]
		j := i + 1
		for j < len(inner) && inner[j] != q {
			if inner[j] == '\\' && j+1 < len(inner) {
				j += 2
				continue
			}
			j++
		}
		if j >= len(inner) {
			return true
		}
		candidate := inner[i+1 : j]
		if blockedCSSResourceReason(candidate) != "" {
			return true
		}
		i = j
	}
	return false
}

func decodeCSSSimpleEscapes(s string) string {
	s = reCSSLineContinuation.ReplaceAllString(s, "")
	s = reCSSHexEscape.ReplaceAllStringFunc(s, func(m string) string {
		sub := reCSSHexEscape.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		cp, err := strconv.ParseInt(sub[1], 16, 32)
		if err != nil || cp <= 0 || cp > 0x10FFFF {
			return ""
		}
		return string(rune(cp))
	})
	return reCSSCharEscape.ReplaceAllString(s, "$1")
}

// Manager maintains built-in and user-supplied themes and supports live reloading.
type Manager struct {
	userDir string
	mu      sync.RWMutex
	themes  map[string]Theme
	order   []string

	errMu   sync.Mutex
	lastErr error
	onError func(error)

	watchWG sync.WaitGroup
}

// NewManager creates a theme Manager backed by built-in themes and optional userDir themes.
func NewManager(userDir string) *Manager {
	m := &Manager{
		userDir: userDir,
		themes:  make(map[string]Theme),
	}
	if err := m.Reload(); err != nil {
		m.reportError(err)
	}
	return m
}

// LastError returns the most recent theme reload or watcher error, if any.
func (m *Manager) LastError() error {
	m.errMu.Lock()
	defer m.errMu.Unlock()
	return m.lastErr
}

// SetErrorHandler installs an optional callback for theme reload/watcher errors.
// If an error has already been recorded, fn is invoked immediately.
func (m *Manager) SetErrorHandler(fn func(error)) {
	m.errMu.Lock()
	m.onError = fn
	pending := m.lastErr
	m.errMu.Unlock()
	if fn != nil && pending != nil {
		fn(pending)
	}
}

func (m *Manager) reportError(err error) {
	if err == nil {
		return
	}
	m.errMu.Lock()
	m.lastErr = err
	fn := m.onError
	m.errMu.Unlock()
	if fn != nil {
		fn(err)
	}
}

// Wait blocks until all active Watch goroutines have returned after context cancellation.
func (m *Manager) Wait() {
	m.watchWG.Wait()
}

// ThemesDir returns the platform-standard directory for user themes.
func ThemesDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "downright", "themes"), nil
}

// Reload rescans userDir and refreshes the active theme registry.
func (m *Manager) Reload() error {
	next := make(map[string]Theme, len(builtinThemes))
	order := make([]string, 0, len(builtinThemes))

	for _, bt := range builtinThemes {
		cp := cloneTheme(bt)
		cp.Version = CurrentVersion
		cp.SchemaVersion = CurrentVersion
		next[cp.ID] = cp
		order = append(order, cp.ID)
	}

	var userIDs []string
	hadErr := false
	if m.userDir != "" {
		entries, err := os.ReadDir(m.userDir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("read themes dir %q: %w", m.userDir, err)
			}
		} else {
			for _, ent := range entries {
				if ent.IsDir() {
					continue
				}
				ext := strings.ToLower(filepath.Ext(ent.Name()))
				if ext != ".toml" && ext != ".json" {
					continue
				}
				fullPath := filepath.Join(m.userDir, ent.Name())
				ut, err := loadUserTheme(fullPath, ext)
				if err != nil {
					hadErr = true
					m.reportError(fmt.Errorf("theme %q: %w", ent.Name(), err))
					continue
				}
				// Built-in themes are authoritative by ID so user files cannot shadow them.
				if _, isBuiltin := next[ut.ID]; isBuiltin {
					continue
				}
				if _, seen := next[ut.ID]; !seen {
					userIDs = append(userIDs, ut.ID)
				}
				next[ut.ID] = ut
			}
		}
	}

	sort.Strings(userIDs)
	order = append(order, userIDs...)

	m.mu.Lock()
	m.themes = next
	m.order = order
	m.mu.Unlock()
	if !hadErr {
		m.errMu.Lock()
		m.lastErr = nil
		m.errMu.Unlock()
	}
	return nil
}

func loadUserTheme(path, ext string) (Theme, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Theme{}, err
	}
	var ut Theme
	switch ext {
	case ".json":
		if err := json.Unmarshal(data, &ut); err != nil {
			return Theme{}, err
		}
	case ".toml":
		if _, err := toml.Decode(string(data), &ut); err != nil {
			return Theme{}, err
		}
	default:
		return Theme{}, fmt.Errorf("unsupported theme extension %q", ext)
	}

	ut.ID = strings.TrimSpace(ut.ID)
	if ut.ID == "" {
		base := filepath.Base(path)
		ut.ID = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if ut.ID == "" {
		return Theme{}, errors.New("theme id is empty")
	}
	// Accept either the documented schema_version field or the legacy version alias.
	// Missing versions default to v1 for backwards compatibility; conflicts and
	// unsupported versions are rejected.
	if ut.Version != 0 && ut.SchemaVersion != 0 && ut.Version != ut.SchemaVersion {
		return Theme{}, fmt.Errorf("theme %q has conflicting version (%d) and schema_version (%d)", ut.ID, ut.Version, ut.SchemaVersion)
	}
	schemaVersion := ut.SchemaVersion
	if schemaVersion == 0 {
		schemaVersion = ut.Version
	}
	if schemaVersion == 0 {
		schemaVersion = CurrentVersion
	}
	if schemaVersion != CurrentVersion {
		return Theme{}, fmt.Errorf("theme %q uses unsupported schema_version %d (want %d)", ut.ID, schemaVersion, CurrentVersion)
	}
	ut.Version = CurrentVersion
	ut.SchemaVersion = CurrentVersion
	ut.Name = strings.TrimSpace(ut.Name)
	if ut.Name == "" {
		ut.Name = ut.ID
	}
	ut.Short = strings.TrimSpace(ut.Short)
	if ut.Short == "" {
		ut.Short = ut.Name
	}

	// Fill any omitted semantic tokens from the matching light/dark built-in baseline.
	// Unknown token keys are dropped and unsafe values are ignored (keeping baseline values).
	baseTheme := builtinThemes[0] // alabaster
	if ut.Dark {
		baseTheme = builtinThemes[1] // charcoal
	}
	merged := maps.Clone(baseTheme.Tokens)
	for k, v := range ut.Tokens {
		if !IsSemanticTokenKey(k) {
			continue
		}
		safe := SanitizeTokenValue(v)
		if safe == "" {
			continue
		}
		merged[k] = safe
	}
	ut.Tokens = merged
	ut.CustomCSS = SanitizeCustomCSS(ut.CustomCSS)
	ut.Source = SourceUser
	return ut, nil
}

// List returns all built-in and user themes in deterministic order.
func (m *Manager) List() []Theme {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]Theme, 0, len(m.order))
	for _, id := range m.order {
		if t, ok := m.themes[id]; ok {
			out = append(out, cloneTheme(t))
		}
	}
	return out
}

// Get returns a copy of the theme with the given id, if present.
func (m *Manager) Get(id string) (Theme, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	t, ok := m.themes[id]
	if !ok {
		return Theme{}, false
	}
	return cloneTheme(t), true
}

// Watch monitors userDir via fsnotify, reloads themes on changes, and invokes onChange until ctx is canceled.
// Startup errors are returned and recorded via LastError/SetErrorHandler. Call Wait after canceling ctx to
// deterministically join the watcher goroutine.
func (m *Manager) Watch(ctx context.Context, onChange func()) error {
	if m.userDir == "" {
		err := errors.New("theme manager has empty userDir")
		m.reportError(err)
		return err
	}
	if err := os.MkdirAll(m.userDir, 0o755); err != nil {
		err = fmt.Errorf("create themes dir %q: %w", m.userDir, err)
		m.reportError(err)
		return err
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		err = fmt.Errorf("create fsnotify watcher: %w", err)
		m.reportError(err)
		return err
	}
	if err := watcher.Add(m.userDir); err != nil {
		_ = watcher.Close()
		err = fmt.Errorf("watch themes dir %q: %w", m.userDir, err)
		m.reportError(err)
		return err
	}

	m.watchWG.Add(1)
	go func() {
		defer m.watchWG.Done()
		defer watcher.Close()
		var debounce *time.Timer
		var debounceCh <-chan time.Time
		stopDebounce := func() {
			if debounce != nil {
				debounce.Stop()
				debounce = nil
			}
			debounceCh = nil
		}
		defer stopDebounce()

		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-watcher.Events:
				if !ok {
					return
				}
				if ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write) || ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
					stopDebounce()
					debounce = time.NewTimer(60 * time.Millisecond)
					debounceCh = debounce.C
				}
			case <-debounceCh:
				debounce = nil
				debounceCh = nil
				if err := m.Reload(); err != nil {
					m.reportError(fmt.Errorf("reload themes: %w", err))
					continue
				}
				if onChange != nil {
					onChange()
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				if err != nil {
					m.reportError(fmt.Errorf("theme watcher: %w", err))
				}
			}
		}
	}()

	return nil
}

func cloneTheme(t Theme) Theme {
	cp := t
	cp.Tokens = maps.Clone(t.Tokens)
	if cp.SchemaVersion == 0 && cp.Version != 0 {
		cp.SchemaVersion = CurrentVersion
	}
	return cp
}

// ContrastRatio computes the WCAG 2.2 contrast ratio (1.0 to 21.0) between two #RGB or #RRGGBB hex colors.
func ContrastRatio(hexA, hexB string) (float64, error) {
	l1, err := relativeLuminance(hexA)
	if err != nil {
		return 0, err
	}
	l2, err := relativeLuminance(hexB)
	if err != nil {
		return 0, err
	}
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05), nil
}

func relativeLuminance(hex string) (float64, error) {
	r, g, b, err := parseHexColor(hex)
	if err != nil {
		return 0, err
	}
	return 0.2126*linearizeChannel(r) + 0.7152*linearizeChannel(g) + 0.0722*linearizeChannel(b), nil
}

func linearizeChannel(c uint8) float64 {
	srgb := float64(c) / 255.0
	if srgb <= 0.04045 {
		return srgb / 12.92
	}
	return math.Pow((srgb+0.055)/1.055, 2.4)
}

// ParseHexRGB parses a 3- or 6-digit hex color string into 8-bit RGB channels.
func ParseHexRGB(hex string) (uint8, uint8, uint8, error) {
	return parseHexColor(hex)
}

func parseHexColor(hex string) (uint8, uint8, uint8, error) {
	s := strings.TrimSpace(hex)
	s = strings.TrimPrefix(s, "#")
	switch len(s) {
	case 3:
		r, err1 := strconv.ParseUint(s[0:1]+s[0:1], 16, 8)
		g, err2 := strconv.ParseUint(s[1:2]+s[1:2], 16, 8)
		b, err3 := strconv.ParseUint(s[2:3]+s[2:3], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return 0, 0, 0, fmt.Errorf("invalid hex color %q", hex)
		}
		return uint8(r), uint8(g), uint8(b), nil
	case 6:
		v, err := strconv.ParseUint(s, 16, 32)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("invalid hex color %q", hex)
		}
		return uint8(v >> 16), uint8((v >> 8) & 0xFF), uint8(v & 0xFF), nil
	default:
		return 0, 0, 0, fmt.Errorf("invalid hex color %q", hex)
	}
}
