package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/markdown"
)

// OpenFileNoRecent opens a Markdown file for headless commands such as render
// and check without recording it in recent files or mutating persisted config.
func (s *Service) OpenFileNoRecent(path string) (DocumentView, error) {
	return s.openFile(path, false)
}

// ExportHTML renders an open document into a self-contained offline HTML
// document styled with the currently active configuration.
func (s *Service) ExportHTML(docID string) (string, error) {
	return s.ExportHTMLWithConfig(docID, s.GetConfig())
}

// ExportHTMLWithConfig renders an open document into standalone HTML using cfg
// without persisting cfg or mutating the active configuration.
func (s *Service) ExportHTMLWithConfig(docID string, cfg config.Config) (string, error) {
	d, ok := s.docs.Get(docID)
	if !ok {
		return "", fmt.Errorf("ops: document %q not found", docID)
	}
	return s.exportContentHTML(d.Title, docID, d.Content, cfg), nil
}

// ExportContentHTML renders arbitrary Markdown content (for example an unsaved
// editor buffer) into standalone HTML using cfg without mutating document state
// or persisted configuration.
func (s *Service) ExportContentHTML(title, docID, content string, cfg config.Config) string {
	return s.exportContentHTML(title, docID, content, cfg)
}

func (s *Service) exportContentHTML(title, docID, content string, cfg config.Config) string {
	cfg = config.Clamp(cfg)
	res := markdown.Render(content, s.markdownOptionsFromConfig(docID, cfg))
	active := s.resolveTheme(cfg.Theme)
	return markdown.ExportHTML(title, res, active.Tokens, cfg.ProseFont, cfg.ViewerWidth, cfg.ViewerMaxWidth)
}

// WriteAtomicFile writes data to dest through a sibling temporary file, fsync,
// and rename. Existing destination permissions are preserved; new files use 0644.
func (s *Service) WriteAtomicFile(dest string, data []byte) error {
	if strings.TrimSpace(dest) == "" {
		return errors.New("ops: empty destination path")
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(dest); err == nil {
		perm = info.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ops: stat destination %q: %w", dest, err)
	}

	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, ".downright-export-*")
	if err != nil {
		return fmt.Errorf("ops: create temp export file in %q: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ops: write temp export file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ops: chmod temp export file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ops: sync temp export file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("ops: close temp export file: %w", err)
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return fmt.Errorf("ops: rename temp export file to %q: %w", dest, err)
	}
	cleanup = false
	return nil
}
