package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/downright/internal/assoc"
	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/markdown"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/theme"
	"github.com/crueber/downright/internal/updater"
)

// TabDocument mirrors frontend/src/lib/types.ts TabDocument.
type TabDocument struct {
	ID         string                 `json:"id"`
	Title      string                 `json:"title"`
	Path       string                 `json:"path"`
	Dirty      bool                   `json:"dirty"`
	Content    string                 `json:"content"`
	LastRender *markdown.RenderResult `json:"lastRender,omitempty"`
}

// UIRenderResult mirrors frontend/src/lib/types.ts RenderResult.
type UIRenderResult struct {
	HTML           string                `json:"html,omitempty"`
	Chunks         []markdown.Chunk      `json:"chunks,omitempty"`
	Blocks         []markdown.Block      `json:"blocks,omitempty"`
	Patches        []markdown.BlockPatch `json:"patches"`
	Incremental    bool                  `json:"incremental,omitempty"`
	FullReplace    bool                  `json:"fullReplace,omitempty"`
	LineShiftAfter int                   `json:"lineShiftAfter,omitempty"`
	LineShiftDelta int                   `json:"lineShiftDelta,omitempty"`
	TOC            []markdown.TOCItem    `json:"toc"`
	Stats          markdown.Stats        `json:"stats"`
	ParseMs        float64               `json:"parseMs"`
}

// SearchResult mirrors frontend/src/lib/types.ts SearchResult.
type SearchResult struct {
	Count   int                    `json:"count"`
	Matches []markdown.SearchMatch `json:"matches"`
}

// SaveResult mirrors frontend/src/lib/types.ts SaveResult.
type SaveResult struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Title   string `json:"title"`
	Dirty   bool   `json:"dirty"`
	SavedAt string `json:"savedAt"`
}

// InitialState mirrors frontend/src/lib/types.ts BootstrapState.
type InitialState struct {
	Tabs       []TabDocument `json:"tabs"`
	ActiveTab  string        `json:"activeTabId,omitempty"`
	Config     config.Config `json:"config"`
	Themes     []theme.Theme `json:"themes"`
	FileAssoc  assoc.Status  `json:"fileAssoc"`
	AppVersion string        `json:"appVersion"`
}

// AppService exposes Downright's operation layer to the Wails v3 frontend.
type AppService struct {
	svc        *ops.Service
	app        *application.App
	openWindow func()
}

// NewAppService constructs an AppService backed by svc.
func NewAppService(svc *ops.Service) *AppService {
	return &AppService{svc: svc}
}

func (s *AppService) bindApp(app *application.App, openWindow func()) {
	s.app = app
	s.openWindow = openWindow
}

func (s *AppService) toTab(d *doc.Document, render markdown.RenderResult) TabDocument {
	r := render
	return TabDocument{
		ID:         d.ID,
		Title:      d.Title,
		Path:       d.Path,
		Dirty:      d.Dirty,
		Content:    d.Content,
		LastRender: &r,
	}
}

// GetInitialState hydrates the frontend on startup.
func (s *AppService) GetInitialState() InitialState {
	boot := s.svc.Bootstrap()
	tabs := make([]TabDocument, 0, len(boot.Documents))
	for _, d := range boot.Documents {
		r := s.svc.RenderMarkdown(d.ID, d.Content)
		tabs = append(tabs, s.toTab(d, r))
	}
	if len(tabs) == 0 {
		if view, err := s.svc.OpenStdin("Welcome.md", welcomeMarkdown); err == nil && view.Document != nil {
			tabs = append(tabs, s.toTab(view.Document, view.Render))
		}
	}
	activeID := ""
	if len(tabs) > 0 {
		activeID = tabs[0].ID
	}
	return InitialState{
		Tabs:       tabs,
		ActiveTab:  activeID,
		Config:     boot.Config,
		Themes:     boot.Themes,
		FileAssoc:  boot.Assoc,
		AppVersion: boot.Version,
	}
}

// RenderDocument updates document content and emits incremental block patches or a full render.
func (s *AppService) RenderDocument(id, content string, settings config.Config, forceFull bool) (UIRenderResult, error) {
	if forceFull {
		if _, err := s.svc.UpdateDocument(id, content); err != nil {
			res := markdown.Render(content, markdown.Options{
				DocID:        id,
				Frontmatter:  settings.Frontmatter,
				Callouts:     settings.Callouts,
				Math:         settings.Math,
				Mermaid:      settings.Mermaid,
				RawHTML:      settings.RawHTML,
				RemoteImages: settings.RemoteImages,
			})
			return UIRenderResult{
				HTML:        res.HTML,
				Chunks:      res.Chunks,
				Blocks:      res.Blocks,
				FullReplace: true,
				TOC:         res.TOC,
				Stats:       res.Stats,
				ParseMs:     res.ParseMs,
			}, nil
		}
		res := markdown.Render(content, markdown.Options{
			DocID:        id,
			Frontmatter:  settings.Frontmatter,
			Callouts:     settings.Callouts,
			Math:         settings.Math,
			Mermaid:      settings.Mermaid,
			RawHTML:      settings.RawHTML,
			RemoteImages: settings.RemoteImages,
		})
		return UIRenderResult{
			HTML:        res.HTML,
			Chunks:      res.Chunks,
			Blocks:      res.Blocks,
			FullReplace: true,
			TOC:         res.TOC,
			Stats:       res.Stats,
			ParseMs:     res.ParseMs,
		}, nil
	}

	upd, err := s.svc.UpdateDocument(id, content)
	if err != nil {
		res := s.svc.RenderMarkdown(id, content)
		return UIRenderResult{
			HTML:        res.HTML,
			Chunks:      res.Chunks,
			Blocks:      res.Blocks,
			FullReplace: true,
			TOC:         res.TOC,
			Stats:       res.Stats,
			ParseMs:     res.ParseMs,
		}, nil
	}
	if upd.HadPrevBlocks && len(upd.Patches) <= 64 {
		patches := upd.Patches
		if patches == nil {
			patches = []markdown.BlockPatch{}
		}
		return UIRenderResult{
			Patches:        patches,
			Incremental:    true,
			LineShiftAfter: upd.SuffixStart,
			LineShiftDelta: upd.LineDelta,
			TOC:            upd.Render.TOC,
			Stats:          upd.Render.Stats,
			ParseMs:        upd.Render.ParseMs,
		}, nil
	}
	return UIRenderResult{
		HTML:        upd.Render.HTML,
		Chunks:      upd.Render.Chunks,
		Blocks:      upd.Render.Blocks,
		FullReplace: true,
		TOC:         upd.Render.TOC,
		Stats:       upd.Render.Stats,
		ParseMs:     upd.Render.ParseMs,
	}, nil
}

// SearchDocument searches an open document (or raw content fallback) cleanly.
func (s *AppService) SearchDocument(id, content, query string) SearchResult {
	matches, err := s.svc.Search(id, query)
	if err != nil {
		matches = markdown.Search(content, query)
	}
	return SearchResult{
		Count:   len(matches),
		Matches: matches,
	}
}

// OpenFileDialog opens a native OS file picker and loads the chosen Markdown file.
func (s *AppService) OpenFileDialog() (*TabDocument, error) {
	if s.app == nil {
		return nil, nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Markdown File").
		AddFilter("Markdown Files", "*.md;*.markdown;*.mdown;*.mkd;*.txt").
		CanChooseFiles(true)
	if win := s.app.Window.Current(); win != nil {
		dlg.AttachToWindow(win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil || path == "" {
		return nil, err
	}
	view, err := s.svc.OpenFile(path)
	if err != nil {
		return nil, err
	}
	tab := s.toTab(view.Document, view.Render)
	return &tab, nil
}

// NewDocument creates a new untitled draft tab.
func (s *AppService) NewDocument() (TabDocument, error) {
	view, err := s.svc.CreateUntitled()
	if err != nil {
		return TabDocument{}, err
	}
	return s.toTab(view.Document, view.Render), nil
}

// GetStressDocument loads the ~420 KB synthetic benchmark document.
func (s *AppService) GetStressDocument() (TabDocument, error) {
	view, err := s.svc.LoadStressDocument()
	if err != nil {
		return TabDocument{}, err
	}
	return s.toTab(view.Document, view.Render), nil
}

// SaveDocument updates content and saves atomically (prompting SaveAs if untitled).
func (s *AppService) SaveDocument(id, content string) (*SaveResult, error) {
	if _, err := s.svc.UpdateDocument(id, content); err != nil {
		return nil, err
	}
	saved, err := s.svc.SaveDocument(id)
	if err != nil {
		if strings.Contains(err.Error(), "no backing path") {
			return s.SaveDocumentAs(id, content)
		}
		return nil, err
	}
	return &SaveResult{
		ID:      saved.ID,
		Path:    saved.Path,
		Title:   saved.Title,
		Dirty:   saved.Dirty,
		SavedAt: time.Now().Format(time.RFC3339),
	}, nil
}

// SaveDocumentAs prompts for a destination path and atomically saves the document.
func (s *AppService) SaveDocumentAs(id, content string) (*SaveResult, error) {
	if _, err := s.svc.UpdateDocument(id, content); err != nil {
		return nil, err
	}
	if s.app == nil {
		return nil, fmt.Errorf("ui: application not initialized")
	}
	dlg := s.app.Dialog.SaveFile().
		SetMessage("Save Markdown File").
		SetFilename("untitled.md").
		AddFilter("Markdown", "*.md;*.markdown")
	if win := s.app.Window.Current(); win != nil {
		dlg.AttachToWindow(win)
	}
	dest, err := dlg.PromptForSingleSelection()
	if err != nil || dest == "" {
		return nil, err
	}
	saved, err := s.svc.SaveDocumentAs(id, dest)
	if err != nil {
		return nil, err
	}
	return &SaveResult{
		ID:      saved.ID,
		Path:    saved.Path,
		Title:   saved.Title,
		Dirty:   saved.Dirty,
		SavedAt: time.Now().Format(time.RFC3339),
	}, nil
}

// CloseDocument closes an open document buffer and cleans up swap state.
func (s *AppService) CloseDocument(id string) error {
	return s.svc.CloseDocument(id)
}

// ReloadDocument reloads an externally modified document from disk.
func (s *AppService) ReloadDocument(id string) (*TabDocument, error) {
	view, err := s.svc.ReloadDocument(id)
	if err != nil {
		return nil, err
	}
	tab := s.toTab(view.Document, view.Render)
	return &tab, nil
}

// UpdateConfig merges partial JSON settings onto the active config and persists atomically.
func (s *AppService) UpdateConfig(partial json.RawMessage) (config.Config, error) {
	cur := s.svc.GetConfig()
	if len(partial) > 0 {
		if err := json.Unmarshal(partial, &cur); err != nil {
			return config.Config{}, err
		}
	}
	return s.svc.UpdateConfig(cur)
}

// GetTheme returns a built-in or user theme by ID.
func (s *AppService) GetTheme(themeID string) (*theme.Theme, error) {
	t, ok := s.svc.GetTheme(themeID)
	if !ok {
		return nil, fmt.Errorf("theme %q not found", themeID)
	}
	return &t, nil
}

// ExportHTML exports the active document as a standalone offline HTML file via SaveFileDialog.
func (s *AppService) ExportHTML(id, content string, settings config.Config) (string, error) {
	if _, err := s.svc.UpdateDocument(id, content); err != nil {
		// Fall back to direct render below if document was in-memory only
	}
	htmlOut, err := s.svc.ExportHTML(id)
	if err != nil {
		res := markdown.Render(content, markdown.Options{
			DocID:        id,
			Frontmatter:  settings.Frontmatter,
			Callouts:     settings.Callouts,
			Math:         settings.Math,
			Mermaid:      settings.Mermaid,
			RawHTML:      settings.RawHTML,
			RemoteImages: settings.RemoteImages,
		})
		t, _ := s.svc.GetTheme(settings.Theme)
		htmlOut = markdown.ExportHTML("Downright Export", res, t.Tokens, settings.ProseFont, settings.ViewerWidth, settings.ViewerMaxWidth)
	}

	if s.app == nil {
		return htmlOut, nil
	}
	dlg := s.app.Dialog.SaveFile().
		SetMessage("Export Standalone HTML").
		SetFilename("document.html").
		AddFilter("HTML Document", "*.html")
	if win := s.app.Window.Current(); win != nil {
		dlg.AttachToWindow(win)
	}
	dest, err := dlg.PromptForSingleSelection()
	if err != nil || dest == "" {
		return "", err
	}
	if err := writeAtomicFile(dest, []byte(htmlOut)); err != nil {
		return "", err
	}
	return dest, nil
}

// RegisterFileAssociations registers Downright as the default handler for .md/.markdown files.
func (s *AppService) RegisterFileAssociations() assoc.RegisterResult {
	return s.svc.RegisterFileAssociations()
}

// CheckForUpdates checks GitHub Releases for a newer signed release.
func (s *AppService) CheckForUpdates() (updater.UpdateInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return s.svc.CheckUpdate(ctx)
}

// InstallUpdate downloads, verifies (Ed25519 + SHA-256), and installs an available update.
func (s *AppService) InstallUpdate() error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return s.svc.ApplyUpdate(ctx, nil)
}

// OpenExternalURL validates URL scheme and opens it in the user's default browser.
func (s *AppService) OpenExternalURL(rawURL string) error {
	if err := s.svc.ValidateExternalURL(rawURL); err != nil {
		return err
	}
	if s.app != nil {
		return s.app.Browser.OpenURL(rawURL)
	}
	return nil
}

// NewWindow opens an additional Downright window.
func (s *AppService) NewWindow() {
	if s.openWindow != nil {
		s.openWindow()
	}
}

func writeAtomicFile(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	tmp, err := os.CreateTemp(dir, ".downright-export-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpPath) }

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		cleanup()
		return err
	}
	return nil
}

const welcomeMarkdown = `---
title: "Welcome to Downright"
status: "Offline Ready"
tags: [markdown, editorial, local-first]
---

# Welcome to Downright

Downright is a fast, strictly offline Markdown viewer and editor built with **Go** and **Wails v3**.

> [!TIP]
> Press **⌘/Ctrl+1** (Read), **⌘/Ctrl+2** (Split), or **⌘/Ctrl+3** (Write) to switch modes, **Alt+W** to toggle **Fluid / Static** width, or **⌘/Ctrl+,** to customize Markdown features, themes, and set Downright as your default ` + "`.md`" + ` app.

## Quick Keyboard Shortcuts

| Action | Shortcut | Notes |
| :--- | :--- | :--- |
| Open file | ` + "`⌘/Ctrl+O`" + ` | Opens into a new tab |
| Save file | ` + "`⌘/Ctrl+S`" + ` | Atomic write to disk |
| Toggle TOC outline | ` + "`⌘/Ctrl+\\`" + ` | Collapsible editorial rail |
| Find in document | ` + "`⌘/Ctrl+F`" + ` | Searches full buffer including offscreen chunks |
| Toggle Fluid / Static width | ` + "`Alt+W`" + ` | Independent Viewer & Editor widths in Settings |
| Settings & ` + "`.md`" + ` takeover | ` + "`⌘/Ctrl+,`" + ` | Themes, KaTeX, Mermaid, Privacy & File Associations |
`
