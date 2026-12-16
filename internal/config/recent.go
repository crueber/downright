package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// MaxRecentFiles bounds the remembered recently opened files list.
const MaxRecentFiles = 10

// RecentFile describes a persisted recently opened Markdown document.
type RecentFile struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	OpenedAt string `json:"openedAt,omitempty"`
}

type recentStore struct {
	SchemaVersion int          `json:"schema_version"`
	Items         []RecentFile `json:"items"`
}

// RecentPath returns the platform-standard path for persisted recent file history.
func RecentPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(base, "downright", "recent.json"), nil
}

// NormalizeRecent validates, deduplicates, backfills titles, and caps recent files to MaxRecentFiles.
func NormalizeRecent(items []RecentFile) []RecentFile {
	out := make([]RecentFile, 0, min(len(items), MaxRecentFiles))
	seen := make(map[string]struct{}, len(items))
	for _, it := range items {
		p := strings.TrimSpace(it.Path)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		title := strings.TrimSpace(it.Title)
		if title == "" {
			title = filepath.Base(p)
		}
		out = append(out, RecentFile{
			Path:     p,
			Title:    title,
			OpenedAt: strings.TrimSpace(it.OpenedAt),
		})
		if len(out) >= MaxRecentFiles {
			break
		}
	}
	return out
}

// AddRecent records filePath at the front of items in MRU order and caps to MaxRecentFiles.
func AddRecent(items []RecentFile, filePath string, now time.Time) []RecentFile {
	p := strings.TrimSpace(filePath)
	if p == "" {
		return NormalizeRecent(items)
	}
	if now.IsZero() {
		now = time.Now()
	}
	next := make([]RecentFile, 0, min(len(items)+1, MaxRecentFiles))
	next = append(next, RecentFile{
		Path:     p,
		Title:    filepath.Base(p),
		OpenedAt: now.UTC().Format(time.RFC3339),
	})
	for _, it := range items {
		if strings.TrimSpace(it.Path) == p {
			continue
		}
		next = append(next, it)
	}
	return NormalizeRecent(next)
}

// RemoveRecent removes filePath from items and returns the normalized slice.
func RemoveRecent(items []RecentFile, filePath string) []RecentFile {
	p := strings.TrimSpace(filePath)
	if p == "" {
		return NormalizeRecent(items)
	}
	next := make([]RecentFile, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Path) == p {
			continue
		}
		next = append(next, it)
	}
	return NormalizeRecent(next)
}

// LoadRecent reads and normalizes recent file history from path.
// A missing file returns an empty non-nil slice and a nil error.
func LoadRecent(path string) ([]RecentFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return []RecentFile{}, nil
		}
		return []RecentFile{}, fmt.Errorf("read recent files %q: %w", path, err)
	}
	var store recentStore
	if err := json.Unmarshal(data, &store); err != nil {
		return []RecentFile{}, fmt.Errorf("decode recent files %q: %w", path, err)
	}
	return NormalizeRecent(store.Items), nil
}

// SaveRecent atomically persists items to path using a temp file, fsync, and rename.
func SaveRecent(path string, items []RecentFile) error {
	norm := NormalizeRecent(items)
	payload, err := json.MarshalIndent(recentStore{
		SchemaVersion: 1,
		Items:         norm,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode recent files: %w", err)
	}
	payload = append(payload, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir %q: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".recent-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp recent file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp recent file: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod temp recent file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temp recent file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp recent file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp recent file: %w", err)
	}
	cleanup = false
	return nil
}
