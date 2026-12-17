package ui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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
	ID               string                 `json:"id"`
	Title            string                 `json:"title"`
	Path             string                 `json:"path"`
	Kind             doc.DocumentKind       `json:"kind"`
	Dirty            bool                   `json:"dirty"`
	Content          string                 `json:"content"`
	ExternalModified bool                   `json:"externalModified,omitempty"`
	LastRender       *markdown.RenderResult `json:"lastRender,omitempty"`
}

// DropNoticePayload mirrors frontend/src/lib/types.ts DropNotice.
type DropNoticePayload struct {
	WindowName string   `json:"windowName"`
	Message    string   `json:"message"`
	Rejected   []string `json:"rejected,omitempty"`
}

// UIRenderResult mirrors frontend/src/lib/types.ts RenderResult.
type UIRenderResult struct {
	HTML           string                `json:"html,omitempty"`
	Chunks         []markdown.Chunk      `json:"chunks,omitempty"`
	Blocks         []markdown.Block      `json:"blocks,omitempty"`
	Patches        []markdown.BlockPatch `json:"patches"`
	Incremental    bool                  `json:"incremental,omitempty"`
	FullReplace    bool                  `json:"fullReplace,omitempty"`
	LineShiftAfter int                   `json:"lineShiftAfter"`
	LineShiftDelta int                   `json:"lineShiftDelta"`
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
	ID      string           `json:"id"`
	Path    string           `json:"path"`
	Title   string           `json:"title"`
	Kind    doc.DocumentKind `json:"kind"`
	Dirty   bool             `json:"dirty"`
	SavedAt string           `json:"savedAt"`
}

// DirtyDocSummary describes an unsaved open document for close/quit confirmation.
type DirtyDocSummary struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Path       string `json:"path"`
	IsUntitled bool   `json:"isUntitled"`
}

// CloseConfirmRequest is emitted to the frontend when window close or app quit
// is intercepted with unsaved edits.
type CloseConfirmRequest struct {
	Scope      string            `json:"scope"` // "window" | "app"
	WindowName string            `json:"windowName"`
	DirtyDocs  []DirtyDocSummary `json:"dirtyDocs"`
}

// InitialState mirrors frontend/src/lib/types.ts BootstrapState.
type InitialState struct {
	Tabs             []TabDocument       `json:"tabs"`
	ActiveTab        string              `json:"activeTabId,omitempty"`
	Folder           *ops.FolderTree     `json:"folder,omitempty"`
	Config           config.Config       `json:"config"`
	RecentFiles      []config.RecentFile `json:"recentFiles"`
	Themes           []theme.Theme       `json:"themes"`
	FileAssoc        assoc.Status        `json:"fileAssoc"`
	AppVersion       string              `json:"appVersion"`
	StartupNotice    string              `json:"startupNotice,omitempty"`
	RecoveredCount   int                 `json:"recoveredCount,omitempty"`
	RecoveryWarnings []string            `json:"recoveryWarnings,omitempty"`
}

type lifecycleCallbacks struct {
	openWindow         func()
	closeWindow        func(windowName string)
	confirmCloseWindow func(windowName string)
	confirmQuit        func()
}

// AppService exposes Downright's operation layer to the Wails v3 frontend.
type AppService struct {
	svc                 *ops.Service
	app                 *application.App
	callbacks           lifecycleCallbacks
	skipDefaultRecent   atomic.Bool
	noticeMu            sync.Mutex
	startupNotice       string
	recoveryNoticeShown bool
	preferredActiveID   string
}

// NewAppService constructs an AppService backed by svc.
func NewAppService(svc *ops.Service) *AppService {
	return &AppService{svc: svc}
}

// SetSkipDefaultRecent controls whether startup falls back directly to Welcome.md instead
// of opening the most recently opened Markdown file when no documents are currently open.
func (s *AppService) SetSkipDefaultRecent(skip bool) {
	s.skipDefaultRecent.Store(skip)
}

// SetStartupNotice records a visible notice about failed startup open operations.
func (s *AppService) SetStartupNotice(message string) {
	s.noticeMu.Lock()
	s.startupNotice = strings.TrimSpace(message)
	s.noticeMu.Unlock()
}

// SetPreferredActiveTab sets the initial active tab ID preferred when multiple tabs exist at startup.
func (s *AppService) SetPreferredActiveTab(id string) {
	s.noticeMu.Lock()
	s.preferredActiveID = strings.TrimSpace(id)
	s.noticeMu.Unlock()
}

func (s *AppService) bindApp(app *application.App, callbacks lifecycleCallbacks) {
	s.app = app
	s.callbacks = callbacks
}

func (s *AppService) toTab(d *doc.Document, render markdown.RenderResult) TabDocument {
	r := render
	kind := d.Kind
	if kind == "" {
		kind = doc.KindMarkdown
	}
	return TabDocument{
		ID:               d.ID,
		Title:            d.Title,
		Path:             d.Path,
		Kind:             kind,
		Dirty:            d.Dirty,
		Content:          d.Content,
		ExternalModified: d.ExternalModified,
		LastRender:       &r,
	}
}

// GetInitialState hydrates the frontend on startup.
func (s *AppService) GetInitialState() InitialState {
	boot := s.svc.Bootstrap()
	var activeFolder *ops.FolderTree
	if tree, ok := s.svc.ActiveFolder(); ok {
		treeCopy := tree
		activeFolder = &treeCopy
	}
	tabs := make([]TabDocument, 0, len(boot.Documents))
	for _, d := range boot.Documents {
		var r markdown.RenderResult
		if d.Kind == doc.KindPlainText {
			r = ops.PlainTextRenderResult(d.Content)
		} else {
			r = s.svc.RenderMarkdown(d.ID, d.Content)
		}
		tabs = append(tabs, s.toTab(d, r))
	}
	if activeFolder == nil {
		if len(tabs) == 0 && !s.skipDefaultRecent.Load() {
			if view, ok := s.svc.OpenMostRecentMarkdown(); ok && view.Document != nil {
				tabs = append(tabs, s.toTab(view.Document, view.Render))
			}
		}
		if len(tabs) == 0 {
			if view, err := s.svc.OpenStdin("Welcome.md", welcomeMarkdown); err == nil && view.Document != nil {
				tabs = append(tabs, s.toTab(view.Document, view.Render))
			}
		}
	}
	s.noticeMu.Lock()
	preferredID := s.preferredActiveID
	notice := s.startupNotice
	s.startupNotice = ""
	showRecovery := !s.recoveryNoticeShown && (boot.RecoveredCount > 0 || len(boot.RecoveryWarnings) > 0)
	if showRecovery {
		s.recoveryNoticeShown = true
	}
	s.noticeMu.Unlock()

	activeID := pickInitialActiveTab(tabs, preferredID, activeFolder, boot.RecoveredCount, s.skipDefaultRecent.Load())

	var recoveryParts []string
	if showRecovery && boot.RecoveredCount > 0 {
		recoveryParts = append(recoveryParts, fmt.Sprintf("Recovered %d unsaved document(s) from crash recovery.", boot.RecoveredCount))
	}
	if showRecovery && len(boot.RecoveryWarnings) > 0 {
		recoveryParts = append(recoveryParts, "Recovery warnings: "+strings.Join(boot.RecoveryWarnings, "; "))
	}
	if len(recoveryParts) > 0 {
		if notice != "" {
			recoveryParts = append(recoveryParts, notice)
		}
		notice = strings.Join(recoveryParts, " ")
	}
	var recoveryWarnings []string
	if showRecovery {
		recoveryWarnings = boot.RecoveryWarnings
	}
	return InitialState{
		Tabs:             tabs,
		ActiveTab:        activeID,
		Folder:           activeFolder,
		Config:           boot.Config,
		RecentFiles:      boot.RecentFiles,
		Themes:           boot.Themes,
		FileAssoc:        boot.Assoc,
		AppVersion:       boot.Version,
		StartupNotice:    notice,
		RecoveredCount:   boot.RecoveredCount,
		RecoveryWarnings: recoveryWarnings,
	}
}

func pickInitialActiveTab(tabs []TabDocument, preferredID string, activeFolder *ops.FolderTree, recoveredCount int, skipRecent bool) string {
	if len(tabs) == 0 {
		return ""
	}
	if preferredID != "" {
		for _, t := range tabs {
			if t.ID == preferredID {
				return t.ID
			}
		}
	}
	if activeFolder != nil && activeFolder.RootPath != "" {
		for _, t := range tabs {
			if t.Path == "" {
				continue
			}
			rel, err := filepath.Rel(activeFolder.RootPath, t.Path)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
				return t.ID
			}
		}
	}
	if recoveredCount > 0 && len(tabs) > recoveredCount && skipRecent {
		return tabs[recoveredCount].ID
	}
	return tabs[0].ID
}

// RenderDocument updates document content using server-owned validated render
// options and returns either incremental block patches or the full render from
// that single render pass. The frontend-supplied settings snapshot is ignored
// so persisted server configuration remains authoritative.
func (s *AppService) RenderDocument(id, content string, _ config.Config, forceFull bool) (UIRenderResult, error) {
	upd, err := s.svc.UpdateDocument(id, content)
	if err != nil {
		return UIRenderResult{}, err
	}
	if upd.Document != nil && upd.Document.Kind == doc.KindPlainText {
		return UIRenderResult{
			TOC:     []markdown.TOCItem{},
			Stats:   upd.Render.Stats,
			ParseMs: upd.Render.ParseMs,
		}, nil
	}
	if !forceFull && upd.HadPrevBlocks && len(upd.Patches) <= 64 {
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
	return fullUIRenderResult(upd.Render), nil
}

func fullUIRenderResult(render markdown.RenderResult) UIRenderResult {
	return UIRenderResult{
		HTML:        render.HTML,
		Chunks:      render.Chunks,
		Blocks:      render.Blocks,
		FullReplace: true,
		TOC:         render.TOC,
		Stats:       render.Stats,
		ParseMs:     render.ParseMs,
	}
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
		SetTitle("Open Markdown or Text File").
		AddFilter("Markdown & Plain Text", "*.md;*.markdown;*.mdown;*.mkd;*.mkdn;*.txt;*.text;*.log").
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
		if errors.Is(err, doc.ErrUnsupportedFileType) {
			return nil, errors.New(FormatUnsupportedDropMessage([]string{filepath.Base(path)}))
		}
		return nil, err
	}
	tab := s.toTab(view.Document, view.Render)
	return &tab, nil
}

// PickFolderDialog opens a native OS directory picker without mutating active folder state.
func (s *AppService) PickFolderDialog() (string, error) {
	if s.app == nil {
		return "", nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false)
	if win := s.app.Window.Current(); win != nil {
		dlg.AttachToWindow(win)
	}
	return dlg.PromptForSingleSelection()
}

// OpenFolderDialog opens a native OS directory picker and activates the selected folder workspace.
func (s *AppService) OpenFolderDialog() (*ops.FolderTree, error) {
	dirPath, err := s.PickFolderDialog()
	if err != nil || dirPath == "" {
		return nil, err
	}
	return s.OpenFolder(dirPath)
}

// OpenFolder activates path as the current folder workspace and returns its filtered tree.
func (s *AppService) OpenFolder(path string) (*ops.FolderTree, error) {
	tree, err := s.svc.OpenFolder(path)
	if err != nil {
		return nil, err
	}
	return &tree, nil
}

// RefreshFolder rescans the currently active folder workspace.
func (s *AppService) RefreshFolder() (*ops.FolderTree, error) {
	tree, err := s.svc.RefreshFolder()
	if err != nil {
		return nil, err
	}
	return &tree, nil
}

// CloseFolder deactivates the current folder workspace.
func (s *AppService) CloseFolder() {
	s.svc.CloseFolder()
}

// OpenFolderFile opens a file inside the active folder workspace as a document buffer.
func (s *AppService) OpenFolderFile(path string) (*TabDocument, error) {
	view, err := s.svc.OpenFolderFile(path)
	if err != nil {
		if errors.Is(err, doc.ErrUnsupportedFileType) {
			return nil, errors.New(FormatUnsupportedDropMessage([]string{filepath.Base(path)}))
		}
		return nil, err
	}
	tab := s.toTab(view.Document, view.Render)
	return &tab, nil
}

// FormatUnsupportedDropMessage returns a concise explanation when one or more non-Markdown files are rejected.
func FormatUnsupportedDropMessage(rejectedNames []string) string {
	if len(rejectedNames) == 0 {
		return ""
	}
	if len(rejectedNames) == 1 {
		return fmt.Sprintf("Downright only opens Markdown (.md) and plain text (.txt) files — “%s” cannot be opened.", rejectedNames[0])
	}
	preview := rejectedNames
	suffix := ""
	if len(preview) > 3 {
		preview = preview[:3]
		suffix = ", …"
	}
	return fmt.Sprintf("Downright only opens Markdown (.md) and plain text (.txt) files — skipped %d unsupported files (%s%s).", len(rejectedNames), strings.Join(preview, ", "), suffix)
}

func handleDroppedPaths(svc *ops.Service, appSvc *AppService, paths []string) (opened []TabDocument, openedFolder *ops.FolderTree, rejectedNames []string, notice string) {
	for _, rawPath := range paths {
		p := strings.TrimSpace(rawPath)
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			tree, err := svc.OpenFolder(p)
			if err != nil {
				rejectedNames = append(rejectedNames, filepath.Base(p))
				continue
			}
			treeCopy := tree
			openedFolder = &treeCopy
			continue
		}
		view, err := svc.OpenFile(p)
		if err != nil {
			rejectedNames = append(rejectedNames, filepath.Base(p))
			continue
		}
		if view.Document != nil {
			opened = append(opened, appSvc.toTab(view.Document, view.Render))
		}
	}
	notice = FormatUnsupportedDropMessage(rejectedNames)
	return opened, openedFolder, rejectedNames, notice
}

func handleDroppedFiles(svc *ops.Service, appSvc *AppService, paths []string) (opened []TabDocument, rejectedNames []string, notice string) {
	opened, _, rejectedNames, notice = handleDroppedPaths(svc, appSvc, paths)
	return opened, rejectedNames, notice
}

// GetRecentFiles returns up to the last 10 recently opened files in MRU order.
func (s *AppService) GetRecentFiles() []config.RecentFile {
	return s.svc.RecentFiles()
}

// OpenRecentFile opens path from recent history, removing it if the file no longer exists on disk.
func (s *AppService) OpenRecentFile(path string) (*TabDocument, error) {
	view, err := s.svc.OpenFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			_, _ = s.svc.RemoveRecentFile(path)
			return nil, fmt.Errorf("file %q no longer exists on disk; removed from Recent Files", filepath.Base(path))
		}
		return nil, err
	}
	tab := s.toTab(view.Document, view.Render)
	return &tab, nil
}

// RemoveRecentFile deletes path from recent file history.
func (s *AppService) RemoveRecentFile(path string) ([]config.RecentFile, error) {
	return s.svc.RemoveRecentFile(path)
}

// ClearRecentFiles clears all remembered recent files.
func (s *AppService) ClearRecentFiles() error {
	return s.svc.ClearRecentFiles()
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

func toSaveResult(saved *doc.Document) *SaveResult {
	kind := saved.Kind
	if kind == "" {
		kind = doc.KindMarkdown
	}
	return &SaveResult{
		ID:      saved.ID,
		Path:    saved.Path,
		Title:   saved.Title,
		Kind:    kind,
		Dirty:   saved.Dirty,
		SavedAt: time.Now().Format(time.RFC3339),
	}
}

func isNoPathError(err error) bool {
	return errors.Is(err, doc.ErrNoPath) || (err != nil && strings.Contains(err.Error(), "no backing path"))
}

// BuildDirtySummaries returns summaries for all currently dirty documents in open order.
func BuildDirtySummaries(svc *ops.Service) []DirtyDocSummary {
	dirty := svc.DirtyDocuments()
	out := make([]DirtyDocSummary, 0, len(dirty))
	for _, d := range dirty {
		out = append(out, DirtyDocSummary{
			ID:         d.ID,
			Title:      d.Title,
			Path:       d.Path,
			IsUntitled: d.IsUntitled || d.Path == "",
		})
	}
	return out
}

// SaveDocument updates content and saves atomically (prompting SaveAs if untitled).
func (s *AppService) SaveDocument(id, content string) (*SaveResult, error) {
	upd, err := s.svc.UpdateDocument(id, content)
	if err != nil {
		return nil, err
	}
	saved, err := s.svc.SaveDocument(id)
	if err != nil {
		if isNoPathError(err) {
			defaultName := "untitled.md"
			if upd.Document != nil && strings.TrimSpace(upd.Document.Title) != "" {
				defaultName = upd.Document.Title
			}
			return s.saveAsWithDefaultName(id, defaultName)
		}
		return nil, err
	}
	return toSaveResult(saved), nil
}

// SaveDocumentAs prompts for a destination path and atomically saves the document.
func (s *AppService) SaveDocumentAs(id, content string) (*SaveResult, error) {
	upd, err := s.svc.UpdateDocument(id, content)
	if err != nil {
		return nil, err
	}
	defaultName := "untitled.md"
	if upd.Document != nil && strings.TrimSpace(upd.Document.Title) != "" {
		defaultName = upd.Document.Title
	}
	return s.saveAsWithDefaultName(id, defaultName)
}

// SaveExistingDocument saves an already-updated backend document without overwriting its content
// (prompting SaveAs if the document has no backing path). Returns (nil, nil) if SaveAs is cancelled.
func (s *AppService) SaveExistingDocument(id string) (*SaveResult, error) {
	saved, err := s.svc.SaveDocument(id)
	if err != nil {
		if isNoPathError(err) {
			defaultName := "untitled.md"
			for _, d := range s.svc.DirtyDocuments() {
				if d.ID == id && strings.TrimSpace(d.Title) != "" {
					defaultName = d.Title
					break
				}
			}
			return s.saveAsWithDefaultName(id, defaultName)
		}
		return nil, err
	}
	return toSaveResult(saved), nil
}

func (s *AppService) saveAsWithDefaultName(id, defaultFilename string) (*SaveResult, error) {
	if s.app == nil {
		return nil, fmt.Errorf("ui: application not initialized")
	}
	if strings.TrimSpace(defaultFilename) == "" {
		defaultFilename = "untitled.md"
	}
	dlg := s.app.Dialog.SaveFile().
		SetMessage("Save Markdown File").
		SetFilename(defaultFilename).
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
	return toSaveResult(saved), nil
}

// GetDirtyDocuments returns summaries of all open documents with unsaved edits.
func (s *AppService) GetDirtyDocuments() []DirtyDocSummary {
	return BuildDirtySummaries(s.svc)
}

// DiscardDirtyDocuments closes all unsaved dirty documents and deletes their swap files.
func (s *AppService) DiscardDirtyDocuments() error {
	return s.svc.DiscardDirtyDocuments()
}

// CloseCurrentWindow closes the requesting window (still subject to the close guard hook).
func (s *AppService) CloseCurrentWindow(windowName string) {
	if s.callbacks.closeWindow != nil {
		s.callbacks.closeWindow(windowName)
	}
}

// ConfirmCloseWindow bypasses the unsaved-changes guard for windowName and closes it.
func (s *AppService) ConfirmCloseWindow(windowName string) {
	if s.callbacks.confirmCloseWindow != nil {
		s.callbacks.confirmCloseWindow(windowName)
	}
}

// ConfirmQuit bypasses the unsaved-changes quit guard and terminates the application.
func (s *AppService) ConfirmQuit() {
	if s.callbacks.confirmQuit != nil {
		s.callbacks.confirmQuit()
	}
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
	prevTheme := s.svc.GetConfig().Theme
	updated, err := s.svc.UpdateConfigFunc(func(cur *config.Config) error {
		if len(partial) > 0 {
			return json.Unmarshal(partial, cur)
		}
		return nil
	})
	if err != nil {
		return config.Config{}, err
	}
	if updated.Theme != prevTheme && s.app != nil {
		bg, _, _ := windowThemeOptions(s.svc.ActiveTheme())
		for _, w := range s.app.Window.GetAll() {
			w.SetBackgroundColour(bg)
		}
	}
	return updated, nil
}

// GetTheme returns a built-in or user theme by ID.
func (s *AppService) GetTheme(themeID string) (*theme.Theme, error) {
	t, ok := s.svc.GetTheme(themeID)
	if !ok {
		return nil, fmt.Errorf("theme %q not found", themeID)
	}
	return &t, nil
}

func defaultExportHTMLFilename(docPath, docTitle string) string {
	var rawName string
	if p := strings.TrimSpace(docPath); p != "" {
		rawName = filepath.Base(p)
	} else {
		rawName = strings.TrimSpace(docTitle)
		rawName = strings.ReplaceAll(rawName, "/", "-")
		rawName = strings.ReplaceAll(rawName, "\\", "-")
	}
	rawName = strings.TrimSpace(rawName)
	if rawName == "" || rawName == "." || rawName == ".." {
		return "document.html"
	}

	ext := strings.ToLower(filepath.Ext(rawName))
	switch ext {
	case ".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mdwn", ".txt", ".text", ".log", ".html", ".htm":
		if stem := strings.TrimSuffix(rawName, filepath.Ext(rawName)); stem != "" {
			rawName = stem
		}
	}
	return rawName + ".html"
}

// ExportHTML exports the active document as a standalone offline HTML file via SaveFileDialog.
func (s *AppService) ExportHTML(id, content string, settings config.Config) (string, error) {
	var docPath, docTitle string
	var matchedDiskDoc bool
	if d, ok := s.svc.GetDocument(id); ok && d != nil {
		docPath = d.Path
		docTitle = d.Title
		matchedDiskDoc = (content == "" || d.Content == content)
	}

	var htmlOut string
	var err error
	if matchedDiskDoc {
		htmlOut, err = s.svc.ExportHTMLWithConfig(id, settings)
	}
	if !matchedDiskDoc || err != nil {
		exportTitle := strings.TrimSpace(docTitle)
		if exportTitle == "" {
			exportTitle = "Downright Export"
		}
		htmlOut = s.svc.ExportContentHTML(exportTitle, id, content, settings)
	}

	if s.app == nil {
		return htmlOut, nil
	}
	dlg := s.app.Dialog.SaveFile().
		SetMessage("Export Standalone HTML").
		SetFilename(defaultExportHTMLFilename(docPath, docTitle)).
		AddFilter("HTML Document", "*.html")
	if docPath != "" {
		if dir := filepath.Dir(docPath); dir != "" && dir != "." {
			dlg.SetDirectory(dir)
		}
	}
	if win := s.app.Window.Current(); win != nil {
		dlg.AttachToWindow(win)
	}
	dest, err := dlg.PromptForSingleSelection()
	if err != nil || dest == "" {
		return "", err
	}
	if err := s.svc.WriteAtomicFile(dest, []byte(htmlOut)); err != nil {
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

// OpenExternalURL validates and normalizes the URL scheme, then opens it in the
// user's default browser (or mail client for safe mailto: links).
func (s *AppService) OpenExternalURL(rawURL string) error {
	normalized, err := s.svc.NormalizeExternalURL(rawURL)
	if err != nil {
		return err
	}
	if s.app != nil {
		return s.app.Browser.OpenURL(normalized)
	}
	return nil
}

// NewWindow opens an additional Downright window.
func (s *AppService) NewWindow() {
	if s.callbacks.openWindow != nil {
		s.callbacks.openWindow()
	}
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
