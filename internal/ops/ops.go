// Package ops implements Downright's unified operation layer shared by the
// desktop UI and the CLI. All document, config, theme, association, and
// update operations flow through Service.
package ops

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/crueber/downright/internal/assoc"
	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/markdown"
	"github.com/crueber/downright/internal/theme"
	"github.com/crueber/downright/internal/updater"
)

// ServiceOptions configures a Service instance. Empty paths fall back to
// OS-standard user directories under os.UserConfigDir()/downright.
type ServiceOptions struct {
	ConfigPath       string
	RecentPath       string
	ThemesDir        string
	RecoveryDir      string
	UpdateRepo       string
	UpdateBaseURL    string
	UpdatePubKeyHex  string
	ExtraAllowedHost string
	HTTPTransport    http.RoundTripper
	ExecutablePath   string
	SkipRestart      bool
	OnExternalChange func(docID string)
	OnThemesChanged  func()
	OnRecentChanged  func(files []config.RecentFile)
	OnQuit           func()
}

// BootstrapState captures the initial application state returned by Bootstrap.
type BootstrapState struct {
	Config      config.Config       `json:"config"`
	RecentFiles []config.RecentFile `json:"recentFiles"`
	Themes      []theme.Theme       `json:"themes"`
	ActiveTheme theme.Theme         `json:"activeTheme"`
	Documents   []*doc.Document     `json:"documents"`
	Assoc       assoc.Status        `json:"assoc"`
	Version     string              `json:"version"`
}

// DocumentView pairs a Document snapshot with its rendered Markdown output.
type DocumentView struct {
	Document *doc.Document         `json:"document"`
	Render   markdown.RenderResult `json:"render"`
}

// UpdateResult is returned by UpdateDocument with the updated Document,
// full RenderResult, incremental block patches, and suffix line-shift metadata.
type UpdateResult struct {
	Document      *doc.Document         `json:"document"`
	Render        markdown.RenderResult `json:"render"`
	Patches       []markdown.BlockPatch `json:"patches"`
	HadPrevBlocks bool                  `json:"-"`
	SuffixStart   int                   `json:"-"`
	LineDelta     int                   `json:"-"`
}

// Service coordinates Downright's config, themes, documents, Markdown engine,
// file associations, and self-updater behind a single concurrency-safe API.
type Service struct {
	mu              sync.RWMutex
	recentSaveMu    sync.Mutex
	cfgPath         string
	recentPath      string
	cfg             config.Config
	recent          []config.RecentFile
	onRecentChanged func(files []config.RecentFile)
	themes          *theme.Manager
	docs            *doc.Manager
	updater         *updater.Client
	blocks          map[string][]markdown.Block
	folderRoot      string
	watchCancel     context.CancelFunc
}

// NewService initializes all subsystems using opts.
func NewService(opts ServiceOptions) (*Service, error) {
	cfgPath := strings.TrimSpace(opts.ConfigPath)
	if cfgPath == "" {
		p, err := config.ConfigPath()
		if err != nil {
			return nil, fmt.Errorf("ops: resolve config path: %w", err)
		}
		cfgPath = p
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("ops: load config: %w", err)
	}

	themesDir := strings.TrimSpace(opts.ThemesDir)
	if themesDir == "" {
		d, err := theme.ThemesDir()
		if err != nil {
			return nil, fmt.Errorf("ops: resolve themes dir: %w", err)
		}
		themesDir = d
	}
	themeMgr := theme.NewManager(themesDir)

	recoveryDir := strings.TrimSpace(opts.RecoveryDir)
	if recoveryDir == "" {
		recoveryDir = filepath.Join(filepath.Dir(cfgPath), "recovery")
	}
	recentPath := strings.TrimSpace(opts.RecentPath)
	if recentPath == "" {
		recentPath = filepath.Join(filepath.Dir(cfgPath), "recent.json")
	}
	recent, _ := config.LoadRecent(recentPath)
	if recent == nil {
		recent = []config.RecentFile{}
	}
	docMgr := doc.NewManager(recoveryDir, opts.OnExternalChange)

	updClient, err := updater.NewClient(updater.Options{
		Repo:             opts.UpdateRepo,
		CurrentVersion:   updater.Version,
		PublicKeyHex:     opts.UpdatePubKeyHex,
		BaseURL:          opts.UpdateBaseURL,
		ExtraAllowedHost: opts.ExtraAllowedHost,
		HTTPTransport:    opts.HTTPTransport,
		ExecutablePath:   opts.ExecutablePath,
		SkipRestart:      opts.SkipRestart,
		OnQuit:           opts.OnQuit,
	})
	if err != nil {
		docMgr.CloseAll()
		return nil, fmt.Errorf("ops: init updater: %w", err)
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())
	if themesDir != "" {
		_ = themeMgr.Watch(watchCtx, opts.OnThemesChanged)
	}

	return &Service{
		cfgPath:         cfgPath,
		recentPath:      recentPath,
		cfg:             cfg,
		recent:          recent,
		onRecentChanged: opts.OnRecentChanged,
		themes:          themeMgr,
		docs:            docMgr,
		updater:         updClient,
		blocks:          make(map[string][]markdown.Block),
		watchCancel:     watchCancel,
	}, nil
}

// Bootstrap returns the initial state required to hydrate the desktop UI.
func (s *Service) Bootstrap() BootstrapState {
	s.mu.RLock()
	cfg := s.cfg
	recent := append([]config.RecentFile(nil), s.recent...)
	s.mu.RUnlock()

	active := s.resolveTheme(cfg.Theme)
	return BootstrapState{
		Config:      cfg,
		RecentFiles: recent,
		Themes:      s.themes.List(),
		ActiveTheme: active,
		Documents:   s.docs.List(),
		Assoc:       assoc.GetStatus(),
		Version:     updater.Version,
	}
}

// OpenFile opens a Markdown file from disk, renders it, and caches its AST blocks.
func (s *Service) OpenFile(path string) (DocumentView, error) {
	return s.openFile(path, true)
}

func (s *Service) openFile(path string, recordRecent bool) (DocumentView, error) {
	d, err := s.docs.OpenFile(path)
	if err != nil {
		return DocumentView{}, err
	}
	if recordRecent {
		s.recordRecent(d.Path)
	}
	return s.renderAndCacheDoc(d), nil
}

// OpenMostRecentMarkdown opens the most recently opened Markdown document from
// recent history that still exists and can be opened cleanly. Non-Markdown files
// and missing/unreadable entries are skipped without mutating recent history or
// performing extra disk writes during startup.
func (s *Service) OpenMostRecentMarkdown() (DocumentView, bool) {
	for _, item := range s.RecentFiles() {
		if !doc.IsMarkdownPath(item.Path) {
			continue
		}
		view, err := s.openFile(item.Path, false)
		if err == nil && view.Document != nil && view.Document.Kind == doc.KindMarkdown {
			return view, true
		}
	}
	return DocumentView{}, false
}

// OpenStdin opens an in-memory document (e.g., piped from stdin).
func (s *Service) OpenStdin(title, content string) (DocumentView, error) {
	d := s.docs.OpenMemory(title, content)
	return s.renderAndCacheDoc(d), nil
}

// CreateUntitled creates a new untitled in-memory document.
func (s *Service) CreateUntitled() (DocumentView, error) {
	d := s.docs.CreateUntitled()
	return s.renderAndCacheDoc(d), nil
}

// LoadStressDocument opens the synthetic ~420 KB benchmark corpus as an in-memory tab.
func (s *Service) LoadStressDocument() (DocumentView, error) {
	d := s.docs.OpenMemory("400kb-stress-benchmark.md", StressDocument())
	return s.renderAndCacheDoc(d), nil
}

// GetDocument returns a snapshot of an open document by ID without mutating dirty state.
func (s *Service) GetDocument(docID string) (*doc.Document, bool) {
	return s.docs.Get(docID)
}

// UpdateDocument updates a document's content, re-renders Markdown (or updates stats for plain text),
// and computes minimal block patches against the previously cached render.
func (s *Service) UpdateDocument(docID, content string) (UpdateResult, error) {
	d, err := s.docs.UpdateContent(docID, content)
	if err != nil {
		return UpdateResult{}, err
	}

	if d.Kind == doc.KindPlainText {
		s.mu.Lock()
		delete(s.blocks, docID)
		s.mu.Unlock()
		return UpdateResult{
			Document: d,
			Render:   PlainTextRenderResult(d.Content),
		}, nil
	}

	opts := s.markdownOptions(docID)
	next := markdown.Render(d.Content, opts)

	s.mu.Lock()
	prev, hadPrev := s.blocks[docID]
	s.blocks[docID] = next.Blocks
	s.mu.Unlock()

	var patches []markdown.BlockPatch
	var suffixStart, lineDelta int
	if hadPrev {
		patches, suffixStart, lineDelta = markdown.DiffBlocksWithShift(prev, next.Blocks)
	}
	return UpdateResult{
		Document:      d,
		Render:        next,
		Patches:       patches,
		HadPrevBlocks: hadPrev,
		SuffixStart:   suffixStart,
		LineDelta:     lineDelta,
	}, nil
}

// SaveDocument atomically saves the document back to its on-disk path.
func (s *Service) SaveDocument(docID string) (*doc.Document, error) {
	return s.docs.Save(docID)
}

// SaveDocumentAs atomically writes the document to newPath.
func (s *Service) SaveDocumentAs(docID, newPath string) (*doc.Document, error) {
	d, err := s.docs.SaveAs(docID, newPath)
	if err != nil {
		return nil, err
	}
	s.recordRecent(d.Path)
	return d, nil
}

// ReloadDocument reloads a document from disk and refreshes its cached render.
func (s *Service) ReloadDocument(docID string) (DocumentView, error) {
	d, err := s.docs.Reload(docID)
	if err != nil {
		return DocumentView{}, err
	}
	return s.renderAndCacheDoc(d), nil
}

// CloseDocument closes an open document and releases its cached render state.
func (s *Service) CloseDocument(docID string) error {
	if err := s.docs.Close(docID); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.blocks, docID)
	s.mu.Unlock()
	return nil
}

// DirtyDocuments returns defensive copies of all open documents with unsaved edits.
func (s *Service) DirtyDocuments() []*doc.Document {
	return s.docs.DirtyDocuments()
}

// HasDirtyDocuments reports whether any open document has unsaved edits.
func (s *Service) HasDirtyDocuments() bool {
	return s.docs.HasDirty()
}

// FlushAllSwaps immediately persists pending crash-recovery swap files for dirty documents.
func (s *Service) FlushAllSwaps() error {
	return s.docs.FlushAllSwaps()
}

// DiscardDirtyDocuments closes all currently dirty open documents and removes their swap files.
func (s *Service) DiscardDirtyDocuments() error {
	dirty := s.docs.DirtyDocuments()
	var firstErr error
	for _, d := range dirty {
		if err := s.CloseDocument(d.ID); err != nil && !errors.Is(err, doc.ErrNotFound) && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// RenderMarkdown is a stateless helper that renders content using current config options.
func (s *Service) RenderMarkdown(docID, content string) markdown.RenderResult {
	return markdown.Render(content, s.markdownOptions(docID))
}

// Search performs a case-insensitive full-document search on an open document.
func (s *Service) Search(docID, query string) ([]markdown.SearchMatch, error) {
	d, ok := s.docs.Get(docID)
	if !ok {
		return nil, fmt.Errorf("ops: document %q not found", docID)
	}
	return markdown.Search(d.Content, query), nil
}

// ExportHTML renders an open document into a self-contained offline HTML document
// styled with the currently active theme.
func (s *Service) ExportHTML(docID string) (string, error) {
	d, ok := s.docs.Get(docID)
	if !ok {
		return "", fmt.Errorf("ops: document %q not found", docID)
	}

	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	res := markdown.Render(d.Content, s.markdownOptionsFromConfig(docID, cfg))
	active := s.resolveTheme(cfg.Theme)
	return markdown.ExportHTML(d.Title, res, active.Tokens, cfg.ProseFont, cfg.ViewerWidth, cfg.ViewerMaxWidth), nil
}

// GetConfig returns a copy of the active configuration.
func (s *Service) GetConfig() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// UpdateConfig clamps, persists atomically, and activates cfg.
func (s *Service) UpdateConfig(cfg config.Config) (config.Config, error) {
	clamped := config.Clamp(cfg)
	if err := config.Save(s.cfgPath, clamped); err != nil {
		return config.Config{}, err
	}
	s.mu.Lock()
	s.cfg = clamped
	s.mu.Unlock()
	return clamped, nil
}

// RecentFiles returns a defensive copy of up to the last 10 opened file records in MRU order.
func (s *Service) RecentFiles() []config.RecentFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]config.RecentFile, len(s.recent))
	copy(out, s.recent)
	return out
}

// SetOnRecentChanged registers a callback invoked whenever the recent files list updates.
func (s *Service) SetOnRecentChanged(fn func(files []config.RecentFile)) {
	s.mu.Lock()
	s.onRecentChanged = fn
	s.mu.Unlock()
}

// RemoveRecentFile deletes path from recent history and persists the updated list.
func (s *Service) RemoveRecentFile(path string) ([]config.RecentFile, error) {
	s.mu.Lock()
	s.recent = config.RemoveRecent(s.recent, path)
	snap := make([]config.RecentFile, len(s.recent))
	copy(snap, s.recent)
	rpath := s.recentPath
	cb := s.onRecentChanged
	s.mu.Unlock()

	if rpath != "" {
		s.recentSaveMu.Lock()
		err := config.SaveRecent(rpath, snap)
		s.recentSaveMu.Unlock()
		if err != nil {
			return snap, err
		}
	}
	if cb != nil {
		cb(append([]config.RecentFile(nil), snap...))
	}
	return snap, nil
}

// ClearRecentFiles empties the persisted recent files history.
func (s *Service) ClearRecentFiles() error {
	s.mu.Lock()
	s.recent = []config.RecentFile{}
	rpath := s.recentPath
	cb := s.onRecentChanged
	s.mu.Unlock()

	if rpath != "" {
		s.recentSaveMu.Lock()
		err := config.SaveRecent(rpath, []config.RecentFile{})
		s.recentSaveMu.Unlock()
		if err != nil {
			return err
		}
	}
	if cb != nil {
		cb([]config.RecentFile{})
	}
	return nil
}

func (s *Service) recordRecent(filePath string) {
	if strings.TrimSpace(filePath) == "" {
		return
	}
	s.mu.Lock()
	s.recent = config.AddRecent(s.recent, filePath, time.Now())
	snap := make([]config.RecentFile, len(s.recent))
	copy(snap, s.recent)
	rpath := s.recentPath
	cb := s.onRecentChanged
	s.mu.Unlock()

	if rpath != "" {
		s.recentSaveMu.Lock()
		_ = config.SaveRecent(rpath, snap)
		s.recentSaveMu.Unlock()
	}
	if cb != nil {
		cb(append([]config.RecentFile(nil), snap...))
	}
}

// ListThemes returns all built-in and user themes.
func (s *Service) ListThemes() []theme.Theme {
	return s.themes.List()
}

// GetTheme returns a theme by ID.
func (s *Service) GetTheme(id string) (theme.Theme, bool) {
	return s.themes.Get(id)
}

// ReloadThemes reloads user themes from disk.
func (s *Service) ReloadThemes() error {
	return s.themes.Reload()
}

// GetAssocStatus reports the OS default Markdown file association status.
func (s *Service) GetAssocStatus() assoc.Status {
	return assoc.GetStatus()
}

// RegisterFileAssociations registers Downright as a Markdown file handler.
func (s *Service) RegisterFileAssociations() assoc.RegisterResult {
	return assoc.Register()
}

// CheckUpdate checks GitHub Releases for a newer version.
func (s *Service) CheckUpdate(ctx context.Context) (updater.UpdateInfo, error) {
	return s.updater.Check(ctx)
}

// ApplyUpdate downloads, verifies, and applies an available update.
func (s *Service) ApplyUpdate(ctx context.Context, cb func(written, total int64)) error {
	return s.updater.Apply(ctx, cb)
}

// SetOnQuit wires the desktop application quit callback used during update restart.
func (s *Service) SetOnQuit(fn func()) {
	s.updater.SetOnQuit(fn)
}

// ValidateExternalURL allows only explicit http/https URLs with a non-empty host
// before opening in the OS browser, blocking javascript:, data:, file:, etc.
func (s *Service) ValidateExternalURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return errors.New("ops: empty external URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("ops: invalid external URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("ops: disallowed URL scheme %q", u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" || strings.TrimSpace(u.Hostname()) == "" {
		return errors.New("ops: external URL missing host")
	}
	return nil
}

// ResolveLocalAsset resolves a document-relative local image/asset path safely.
func (s *Service) ResolveLocalAsset(docID, relPath string) (string, error) {
	return s.docs.ResolveLocalAsset(docID, relPath)
}

// Version returns the compiled Downright version string.
func (s *Service) Version() string {
	return updater.Version
}

// Close releases background file watchers and document managers.
func (s *Service) Close() error {
	if s.watchCancel != nil {
		s.watchCancel()
	}
	s.docs.CloseAll()
	return nil
}

// PlainTextRenderResult builds an empty-HTML RenderResult with line, word, byte, and read-time stats.
func PlainTextRenderResult(content string) markdown.RenderResult {
	lines := 1
	if content == "" {
		lines = 0
	} else {
		lines = strings.Count(content, "\n") + 1
		if strings.HasSuffix(content, "\n") && len(content) > 0 {
			lines--
		}
	}
	words := len(strings.Fields(content))
	readMinutes := (words + 199) / 200
	if readMinutes < 1 {
		readMinutes = 1
	}
	return markdown.RenderResult{
		HTML: "",
		TOC:  []markdown.TOCItem{},
		Stats: markdown.Stats{
			Lines:       lines,
			Words:       words,
			Bytes:       len(content),
			Blocks:      0,
			ReadMinutes: readMinutes,
		},
	}
}

func (s *Service) renderAndCacheDoc(d *doc.Document) DocumentView {
	if d.Kind == doc.KindPlainText {
		s.mu.Lock()
		delete(s.blocks, d.ID)
		s.mu.Unlock()
		return DocumentView{
			Document: d,
			Render:   PlainTextRenderResult(d.Content),
		}
	}
	res := markdown.Render(d.Content, s.markdownOptions(d.ID))
	s.mu.Lock()
	s.blocks[d.ID] = res.Blocks
	s.mu.Unlock()
	return DocumentView{
		Document: d,
		Render:   res,
	}
}

func (s *Service) markdownOptions(docID string) markdown.Options {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	return s.markdownOptionsFromConfig(docID, cfg)
}

func (s *Service) markdownOptionsFromConfig(docID string, cfg config.Config) markdown.Options {
	return markdown.Options{
		DocID:        docID,
		Frontmatter:  cfg.Frontmatter,
		Callouts:     cfg.Callouts,
		Math:         cfg.Math,
		Mermaid:      cfg.Mermaid,
		RawHTML:      cfg.RawHTML,
		RemoteImages: cfg.RemoteImages,
	}
}

// ActiveTheme returns the currently configured theme definition, falling back to
// Alabaster if the configured theme ID no longer exists.
func (s *Service) ActiveTheme() theme.Theme {
	s.mu.RLock()
	themeID := s.cfg.Theme
	s.mu.RUnlock()
	return s.resolveTheme(themeID)
}

func (s *Service) resolveTheme(id string) theme.Theme {
	if t, ok := s.themes.Get(id); ok {
		return t
	}
	if t, ok := s.themes.Get("alabaster"); ok {
		return t
	}
	list := s.themes.List()
	if len(list) > 0 {
		return list[0]
	}
	return theme.Theme{}
}
