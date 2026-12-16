// Package doc manages open Downright Markdown documents, atomic persistence,
// crash-recovery swap files, external file-change watching, and safe local asset resolution.
package doc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsnotify"
)

var (
	// ErrNotFound is returned when a document ID is not open in the Manager.
	ErrNotFound = errors.New("document not found")
	// ErrNoPath is returned when Save is called on a document without a backing file path.
	ErrNoPath = errors.New("document has no backing path; use SaveAs")
	// ErrUnsafeAssetPath is returned when a local asset path escapes the document's base directory.
	ErrUnsafeAssetPath = errors.New("unsafe local asset path")
)

const (
	// DefaultSwapDebounce is the idle delay before persisting a crash-recovery swap file.
	DefaultSwapDebounce = 2 * time.Second
	// DefaultSwapMaxWait bounds how long continuous typing can defer a swap write.
	DefaultSwapMaxWait = 5 * time.Second
)

// Document represents an open Markdown or plain-text document in Downright.
type Document struct {
	ID         string       `json:"id"`
	Path       string       `json:"path"`
	Title      string       `json:"title"`
	Kind       DocumentKind `json:"kind"` // "markdown" | "plaintext"
	Content    string       `json:"content"`
	LineEnding string       `json:"lineEnding"` // "LF" | "CRLF"
	Dirty      bool         `json:"dirty"`
	BaseDir    string       `json:"baseDir"`
	ModTime    time.Time    `json:"modTime"`
	IsUntitled bool         `json:"isUntitled"`
}

type docEntry struct {
	doc            Document
	perm           fs.FileMode
	ignoreUntil    time.Time
	contentGen     uint64
	cleanGen       uint64
	swappedGen     uint64
	swapPending    bool
	firstPendingAt time.Time
	swapDueAt      time.Time
}

type swapSnapshot struct {
	doc Document
	gen uint64
}

type swapRecord struct {
	ID         string `json:"id"`
	Path       string `json:"path"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	LineEnding string `json:"lineEnding"`
	UpdatedAt  string `json:"updatedAt"`
}

// Manager coordinates open documents, crash-recovery swap files, atomic saves,
// external disk change detection, and local relative asset path resolution.
type Manager struct {
	recoveryDir      string
	onExternalChange func(docID string)

	mu           sync.RWMutex
	docs         map[string]*docEntry
	order        []string
	watchedDirs  map[string]int
	nextID       atomic.Uint64
	untitledSeq  atomic.Uint64
	closed       bool
	swapDebounce time.Duration
	swapMaxWait  time.Duration

	swapWakeCh chan struct{}
	swapMu     sync.Mutex
	swapWrites atomic.Uint64

	watcher *fsnotify.Watcher
	doneCh  chan struct{}
	wg      sync.WaitGroup
}

// NewManager constructs a document Manager storing crash-recovery swap files in recoveryDir
// and invoking onExternalChange when an open backing file is modified externally.
func NewManager(recoveryDir string, onExternalChange func(docID string)) *Manager {
	m := &Manager{
		recoveryDir:      recoveryDir,
		onExternalChange: onExternalChange,
		docs:             make(map[string]*docEntry),
		watchedDirs:      make(map[string]int),
		swapDebounce:     DefaultSwapDebounce,
		swapMaxWait:      DefaultSwapMaxWait,
		swapWakeCh:       make(chan struct{}, 1),
		doneCh:           make(chan struct{}),
	}

	if w, err := fsnotify.NewWatcher(); err == nil {
		m.watcher = w
		m.wg.Add(1)
		go m.watchLoop(w)
	}
	if m.recoveryDir != "" {
		m.wg.Add(1)
		go m.swapLoop()
	}

	return m
}

// SetSwapTiming configures the idle debounce and maximum wait before writing swap files.
// Intended primarily for deterministic testing; negative durations are clamped to 0.
func (m *Manager) SetSwapTiming(debounce, maxWait time.Duration) {
	if debounce < 0 {
		debounce = 0
	}
	if maxWait < 0 {
		maxWait = 0
	}
	m.mu.Lock()
	m.swapDebounce = debounce
	m.swapMaxWait = maxWait
	m.mu.Unlock()
	m.wakeSwapLoop()
}

// SwapWriteCount reports the total number of completed background/flushed swap file writes.
func (m *Manager) SwapWriteCount() uint64 {
	return m.swapWrites.Load()
}

func (m *Manager) newDocID() string {
	n := m.nextID.Add(1)
	return fmt.Sprintf("doc-%d", n)
}

// OpenFile reads path from disk, detects line endings, registers it with the watcher,
// and returns a copy of the opened Document.
func (m *Manager) OpenFile(path string) (*Document, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path %q: %w", path, err)
	}
	if canonical, err := filepath.EvalSymlinks(absPath); err == nil {
		absPath = canonical
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", absPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%w: %q is a directory", ErrUnsupportedFileType, filepath.Base(absPath))
	}

	raw, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", absPath, err)
	}
	kind, err := ClassifyFile(absPath, raw)
	if err != nil {
		return nil, err
	}

	lineEnding, normalized := detectAndNormalize(raw)
	baseDir := filepath.Dir(absPath)

	m.mu.Lock()
	defer m.mu.Unlock()

	// Reuse existing open document if the same canonical file is already open.
	for _, id := range m.order {
		if ent, ok := m.docs[id]; ok && ent.doc.Path == absPath {
			cp := ent.doc
			return &cp, nil
		}
	}

	id := m.newDocID()
	doc := Document{
		ID:         id,
		Path:       absPath,
		Title:      filepath.Base(absPath),
		Kind:       kind,
		Content:    normalized,
		LineEnding: lineEnding,
		Dirty:      false,
		BaseDir:    baseDir,
		ModTime:    info.ModTime(),
		IsUntitled: false,
	}
	m.docs[id] = &docEntry{
		doc:  doc,
		perm: info.Mode().Perm(),
	}
	m.order = append(m.order, id)
	m.watchDirLocked(baseDir)

	cp := doc
	return &cp, nil
}

// OpenMemory creates a non-file-backed Document initialized with title and content.
func (m *Manager) OpenMemory(title, content string) *Document {
	if strings.TrimSpace(title) == "" {
		title = "Untitled.md"
	}
	le, norm := detectAndNormalize([]byte(content))

	m.mu.Lock()
	defer m.mu.Unlock()

	id := m.newDocID()
	doc := Document{
		ID:         id,
		Title:      title,
		Kind:       KindMarkdown,
		Content:    norm,
		LineEnding: le,
		Dirty:      false,
		IsUntitled: false,
	}
	m.docs[id] = &docEntry{doc: doc, perm: 0o644}
	m.order = append(m.order, id)
	cp := doc
	return &cp
}

// CreateUntitled creates a new empty untitled Document.
func (m *Manager) CreateUntitled() *Document {
	seq := m.untitledSeq.Add(1)
	title := fmt.Sprintf("Untitled-%d.md", seq)

	m.mu.Lock()
	defer m.mu.Unlock()

	id := m.newDocID()
	doc := Document{
		ID:         id,
		Title:      title,
		Kind:       KindMarkdown,
		Content:    "",
		LineEnding: "LF",
		Dirty:      false,
		IsUntitled: true,
	}
	m.docs[id] = &docEntry{doc: doc, perm: 0o644}
	m.order = append(m.order, id)
	cp := doc
	return &cp
}

// Get returns a defensive copy of the Document identified by docID.
func (m *Manager) Get(docID string) (*Document, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ent, ok := m.docs[docID]
	if !ok {
		return nil, false
	}
	cp := ent.doc
	return &cp, true
}

// List returns defensive copies of all open Documents in open order.
func (m *Manager) List() []*Document {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]*Document, 0, len(m.order))
	for _, id := range m.order {
		if ent, ok := m.docs[id]; ok {
			cp := ent.doc
			out = append(out, &cp)
		}
	}
	return out
}

// HasDirty reports whether any open document has unsaved changes.
func (m *Manager) HasDirty() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, id := range m.order {
		if ent, ok := m.docs[id]; ok && ent.doc.Dirty {
			return true
		}
	}
	return false
}

// DirtyDocuments returns defensive copies of all open Documents with unsaved changes in open order.
func (m *Manager) DirtyDocuments() []*Document {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []*Document
	for _, id := range m.order {
		if ent, ok := m.docs[id]; ok && ent.doc.Dirty {
			cp := ent.doc
			out = append(out, &cp)
		}
	}
	return out
}

// UpdateContent replaces the in-memory content of docID, marks it dirty,
// and schedules a debounced crash-recovery swap write if recoveryDir is configured.
func (m *Manager) UpdateContent(docID, content string) (*Document, error) {
	_, norm := detectAndNormalize([]byte(content))

	m.mu.Lock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	ent.doc.Content = norm
	ent.doc.Dirty = true
	ent.contentGen++

	shouldWake := false
	if m.recoveryDir != "" && !m.closed {
		now := time.Now()
		if !ent.swapPending {
			ent.swapPending = true
			ent.firstPendingAt = now
		}
		dueAt := now.Add(m.swapDebounce)
		if m.swapMaxWait > 0 {
			maxAt := ent.firstPendingAt.Add(m.swapMaxWait)
			if maxAt.Before(dueAt) {
				dueAt = maxAt
			}
		}
		ent.swapDueAt = dueAt
		shouldWake = true
	}
	cp := ent.doc
	m.mu.Unlock()

	if shouldWake {
		m.wakeSwapLoop()
	}
	return &cp, nil
}

// Save atomically writes docID back to its backing file, preserving original permissions and CRLF/LF endings.
func (m *Manager) Save(docID string) (*Document, error) {
	m.mu.Lock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	if ent.doc.Path == "" || ent.doc.IsUntitled {
		m.mu.Unlock()
		return nil, ErrNoPath
	}

	targetPath := ent.doc.Path
	perm := ent.perm
	if perm == 0 {
		perm = 0o644
	}
	payload := encodeLineEndings(ent.doc.Content, ent.doc.LineEnding)
	savedGen := ent.contentGen
	ent.ignoreUntil = time.Now().Add(400 * time.Millisecond)
	m.mu.Unlock()

	modTime, err := writeFileAtomic(targetPath, payload, perm)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	ent, ok = m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	ent.doc.ModTime = modTime
	ent.ignoreUntil = time.Now().Add(250 * time.Millisecond)
	shouldRemoveSwap := ent.contentGen == savedGen
	if shouldRemoveSwap {
		ent.doc.Dirty = false
		ent.cleanGen = savedGen
		ent.swapPending = false
		ent.firstPendingAt = time.Time{}
		ent.swapDueAt = time.Time{}
	}
	cp := ent.doc
	m.mu.Unlock()

	if shouldRemoveSwap {
		m.swapMu.Lock()
		m.removeSwap(docID)
		m.swapMu.Unlock()
	}
	return &cp, nil
}

// SaveAs binds docID to newPath, writes it atomically, clears Dirty, and updates file watching.
func (m *Manager) SaveAs(docID, newPath string) (*Document, error) {
	absPath, err := filepath.Abs(newPath)
	if err != nil {
		return nil, fmt.Errorf("resolve save path %q: %w", newPath, err)
	}
	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return nil, fmt.Errorf("create parent dir: %w", err)
	}
	if dirReal, err := filepath.EvalSymlinks(filepath.Dir(absPath)); err == nil {
		absPath = filepath.Join(dirReal, filepath.Base(absPath))
	}

	m.mu.Lock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	perm := ent.perm
	if perm == 0 {
		perm = 0o644
	}
	payload := encodeLineEndings(ent.doc.Content, ent.doc.LineEnding)
	savedGen := ent.contentGen
	oldBase := ent.doc.BaseDir
	newBase := filepath.Dir(absPath)
	ent.ignoreUntil = time.Now().Add(400 * time.Millisecond)
	m.mu.Unlock()

	modTime, err := writeFileAtomic(absPath, payload, perm)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	ent, ok = m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	ent.doc.Path = absPath
	ent.doc.Title = filepath.Base(absPath)
	ent.doc.Kind = KindForPath(absPath)
	ent.doc.BaseDir = newBase
	ent.doc.IsUntitled = false
	ent.doc.ModTime = modTime
	ent.ignoreUntil = time.Now().Add(250 * time.Millisecond)
	shouldRemoveSwap := ent.contentGen == savedGen
	if shouldRemoveSwap {
		ent.doc.Dirty = false
		ent.cleanGen = savedGen
		ent.swapPending = false
		ent.firstPendingAt = time.Time{}
		ent.swapDueAt = time.Time{}
	}
	if oldBase != newBase {
		if oldBase != "" {
			m.unwatchDirLocked(oldBase)
		}
		m.watchDirLocked(newBase)
	}
	cp := ent.doc
	m.mu.Unlock()

	if shouldRemoveSwap {
		m.swapMu.Lock()
		m.removeSwap(docID)
		m.swapMu.Unlock()
	}
	return &cp, nil
}

// Reload discards unsaved edits on docID and reloads content and metadata from disk.
func (m *Manager) Reload(docID string) (*Document, error) {
	m.mu.RLock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.RUnlock()
		return nil, ErrNotFound
	}
	targetPath := ent.doc.Path
	m.mu.RUnlock()

	if targetPath == "" {
		return nil, ErrNoPath
	}

	info, err := os.Stat(targetPath)
	if err != nil {
		return nil, fmt.Errorf("stat %q: %w", targetPath, err)
	}
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", targetPath, err)
	}
	le, norm := detectAndNormalize(raw)

	m.mu.Lock()
	ent, ok = m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return nil, ErrNotFound
	}
	ent.doc.Content = norm
	ent.doc.LineEnding = le
	ent.doc.Dirty = false
	ent.doc.ModTime = info.ModTime()
	ent.perm = info.Mode().Perm()
	ent.contentGen++
	ent.cleanGen = ent.contentGen
	ent.swapPending = false
	ent.firstPendingAt = time.Time{}
	ent.swapDueAt = time.Time{}
	cp := ent.doc
	m.mu.Unlock()

	m.swapMu.Lock()
	m.removeSwap(docID)
	m.swapMu.Unlock()
	return &cp, nil
}

// Close removes docID from the Manager, cleans up its recovery swap file, and stops watching unused directories.
func (m *Manager) Close(docID string) error {
	m.mu.Lock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	baseDir := ent.doc.BaseDir
	delete(m.docs, docID)
	for i, id := range m.order {
		if id == docID {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	if baseDir != "" {
		m.unwatchDirLocked(baseDir)
	}
	m.mu.Unlock()

	m.swapMu.Lock()
	m.removeSwap(docID)
	m.swapMu.Unlock()
	return nil
}

// CloseAll closes the fsnotify watcher, waits for background goroutines to exit, and clears open docs.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	m.closed = true
	for id := range m.docs {
		delete(m.docs, id)
	}
	m.order = nil
	m.watchedDirs = make(map[string]int)
	w := m.watcher
	m.watcher = nil
	m.mu.Unlock()

	select {
	case <-m.doneCh:
	default:
		close(m.doneCh)
	}
	if w != nil {
		_ = w.Close()
	}
	m.wg.Wait()
}

// ResolveLocalAsset safely resolves relPath relative to docID's BaseDir,
// decoding URL percent-encoding, stripping query/fragment suffixes, and
// rejecting absolute paths, `..` traversal, and symlink escapes outside BaseDir.
func (m *Manager) ResolveLocalAsset(docID, relPath string) (string, error) {
	if relPath == "" || strings.ContainsRune(relPath, '\x00') {
		return "", ErrUnsafeAssetPath
	}

	m.mu.RLock()
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.RUnlock()
		return "", ErrNotFound
	}
	baseDir := ent.doc.BaseDir
	m.mu.RUnlock()

	if baseDir == "" {
		return "", ErrUnsafeAssetPath
	}

	// Strip URL query/fragment before percent-decoding so literal %23/%3F in filenames survive.
	pathPart := relPath
	if idx := strings.IndexAny(pathPart, "?#"); idx >= 0 {
		pathPart = pathPart[:idx]
	}
	if pathPart == "" {
		return "", ErrUnsafeAssetPath
	}

	baseReal, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", fmt.Errorf("resolve base dir: %w", err)
	}

	decoded := lenientPathUnescape(pathPart)
	resolved, rerr := resolveConfinedAsset(baseReal, decoded)
	if rerr == nil {
		return resolved, nil
	}
	if errors.Is(rerr, ErrUnsafeAssetPath) {
		return "", rerr
	}
	if errors.Is(rerr, os.ErrNotExist) && decoded != pathPart {
		return resolveConfinedAsset(baseReal, pathPart)
	}
	return "", rerr
}

func lenientPathUnescape(s string) string {
	if !strings.ContainsRune(s, '%') {
		return s
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if hi, ok1 := unhexByte(s[i+1]); ok1 {
				if lo, ok2 := unhexByte(s[i+2]); ok2 {
					out = append(out, (hi<<4)|lo)
					i += 2
					continue
				}
			}
		}
		out = append(out, s[i])
	}
	return string(out)
}

func unhexByte(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func resolveConfinedAsset(baseReal, relPath string) (string, error) {
	if relPath == "" || strings.ContainsRune(relPath, '\x00') {
		return "", ErrUnsafeAssetPath
	}

	// Normalize slash variants and reject absolute or rooted paths immediately.
	slashPath := strings.ReplaceAll(relPath, "\\", "/")
	if strings.HasPrefix(slashPath, "/") || filepath.IsAbs(relPath) || filepath.IsAbs(filepath.FromSlash(slashPath)) {
		return "", ErrUnsafeAssetPath
	}
	// Reject Windows drive prefix like "C:..."
	if len(slashPath) >= 2 && slashPath[1] == ':' {
		return "", ErrUnsafeAssetPath
	}

	cleaned := filepath.Clean(filepath.FromSlash(slashPath))
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) || filepath.IsAbs(cleaned) {
		return "", ErrUnsafeAssetPath
	}

	candidate := filepath.Join(baseReal, cleaned)
	targetReal, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve asset %q: %w", relPath, err)
	}

	relFromBase, err := filepath.Rel(baseReal, targetReal)
	if err != nil || relFromBase == "." || relFromBase == ".." || strings.HasPrefix(relFromBase, ".."+string(filepath.Separator)) || filepath.IsAbs(relFromBase) {
		return "", ErrUnsafeAssetPath
	}

	info, err := os.Stat(targetReal)
	if err != nil {
		return "", fmt.Errorf("stat asset %q: %w", relPath, err)
	}
	if info.IsDir() {
		return "", ErrUnsafeAssetPath
	}

	return targetReal, nil
}

func (m *Manager) watchDirLocked(dir string) {
	if m.watcher == nil || dir == "" {
		return
	}
	count := m.watchedDirs[dir]
	if count == 0 {
		_ = m.watcher.Add(dir)
	}
	m.watchedDirs[dir] = count + 1
}

func (m *Manager) unwatchDirLocked(dir string) {
	if m.watcher == nil || dir == "" {
		return
	}
	count := m.watchedDirs[dir]
	if count <= 1 {
		delete(m.watchedDirs, dir)
		_ = m.watcher.Remove(dir)
		return
	}
	m.watchedDirs[dir] = count - 1
}

func (m *Manager) watchLoop(w *fsnotify.Watcher) {
	defer m.wg.Done()

	var mu sync.Mutex
	timers := make(map[string]*time.Timer)

	scheduleNotify := func(docID string) {
		mu.Lock()
		defer mu.Unlock()
		if t, ok := timers[docID]; ok {
			t.Stop()
		}
		timers[docID] = time.AfterFunc(45*time.Millisecond, func() {
			select {
			case <-m.doneCh:
				return
			default:
			}
			if m.onExternalChange != nil {
				m.onExternalChange(docID)
			}
		})
	}

	defer func() {
		mu.Lock()
		for _, t := range timers {
			t.Stop()
		}
		mu.Unlock()
	}()

	for {
		select {
		case <-m.doneCh:
			return
		case ev, ok := <-w.Events:
			if !ok {
				return
			}
			if !(ev.Has(fsnotify.Write) || ev.Has(fsnotify.Create) || ev.Has(fsnotify.Rename)) {
				continue
			}
			evPath := ev.Name
			if canonical, err := filepath.EvalSymlinks(evPath); err == nil {
				evPath = canonical
			}

			var matchedIDs []string
			now := time.Now()
			m.mu.RLock()
			for id, ent := range m.docs {
				if ent.doc.Path != "" && ent.doc.Path == evPath {
					if now.Before(ent.ignoreUntil) {
						continue
					}
					matchedIDs = append(matchedIDs, id)
				}
			}
			m.mu.RUnlock()

			for _, id := range matchedIDs {
				scheduleNotify(id)
			}
		case _, ok := <-w.Errors:
			if !ok {
				return
			}
		}
	}
}

// FlushSwap immediately persists any pending crash-recovery swap file for docID.
func (m *Manager) FlushSwap(docID string) error {
	if m.recoveryDir == "" {
		return nil
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	ent, ok := m.docs[docID]
	if !ok {
		m.mu.Unlock()
		return ErrNotFound
	}
	if !ent.doc.Dirty || ent.contentGen <= ent.swappedGen {
		ent.swapPending = false
		ent.firstPendingAt = time.Time{}
		ent.swapDueAt = time.Time{}
		m.mu.Unlock()
		return nil
	}
	snap := swapSnapshot{
		doc: ent.doc,
		gen: ent.contentGen,
	}
	ent.swapPending = false
	ent.firstPendingAt = time.Time{}
	ent.swapDueAt = time.Time{}
	m.mu.Unlock()

	return m.writeSwapGuarded(snap.doc, snap.gen)
}

// FlushAllSwaps immediately persists pending crash-recovery swap files for all dirty open documents.
func (m *Manager) FlushAllSwaps() error {
	if m.recoveryDir == "" {
		return nil
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	var snaps []swapSnapshot
	for _, id := range m.order {
		ent, ok := m.docs[id]
		if !ok || !ent.doc.Dirty || ent.contentGen <= ent.swappedGen {
			continue
		}
		snaps = append(snaps, swapSnapshot{
			doc: ent.doc,
			gen: ent.contentGen,
		})
		ent.swapPending = false
		ent.firstPendingAt = time.Time{}
		ent.swapDueAt = time.Time{}
	}
	m.mu.Unlock()

	var firstErr error
	for _, snap := range snaps {
		if err := m.writeSwapGuarded(snap.doc, snap.gen); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (m *Manager) wakeSwapLoop() {
	if m.swapWakeCh == nil {
		return
	}
	select {
	case m.swapWakeCh <- struct{}{}:
	default:
	}
}

func stopAndDrainTimer(t *time.Timer) {
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

func (m *Manager) swapLoop() {
	defer m.wg.Done()

	timer := time.NewTimer(time.Hour)
	stopAndDrainTimer(timer)
	defer timer.Stop()

	for {
		now := time.Now()
		var due []swapSnapshot
		var nextDueAt time.Time

		m.mu.Lock()
		if m.closed {
			m.mu.Unlock()
			return
		}
		for _, ent := range m.docs {
			if !ent.swapPending {
				continue
			}
			if !now.Before(ent.swapDueAt) {
				if ent.doc.Dirty && ent.contentGen > ent.cleanGen {
					due = append(due, swapSnapshot{
						doc: ent.doc,
						gen: ent.contentGen,
					})
				}
				ent.swapPending = false
				ent.firstPendingAt = time.Time{}
				ent.swapDueAt = time.Time{}
			} else if nextDueAt.IsZero() || ent.swapDueAt.Before(nextDueAt) {
				nextDueAt = ent.swapDueAt
			}
		}
		m.mu.Unlock()

		for _, snap := range due {
			_ = m.writeSwapGuarded(snap.doc, snap.gen)
		}

		if len(due) > 0 {
			// Re-evaluate deadlines in case writes took long enough for other entries to come due.
			continue
		}

		if nextDueAt.IsZero() {
			select {
			case <-m.doneCh:
				return
			case <-m.swapWakeCh:
			}
			continue
		}

		wait := time.Until(nextDueAt)
		if wait <= 0 {
			continue
		}
		timer.Reset(wait)
		select {
		case <-m.doneCh:
			stopAndDrainTimer(timer)
			return
		case <-m.swapWakeCh:
			stopAndDrainTimer(timer)
		case <-timer.C:
		}
	}
}

func (m *Manager) writeSwapGuarded(snap Document, snapGen uint64) error {
	m.swapMu.Lock()
	defer m.swapMu.Unlock()

	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return nil
	}
	ent, ok := m.docs[snap.ID]
	stillDirty := ok && ent.doc.Dirty && snapGen > ent.cleanGen
	m.mu.RUnlock()

	if !stillDirty {
		return nil
	}
	if err := m.writeSwap(snap); err != nil {
		return err
	}
	m.swapWrites.Add(1)

	m.mu.Lock()
	if !m.closed {
		if ent, ok := m.docs[snap.ID]; ok && snapGen > ent.swappedGen {
			ent.swappedGen = snapGen
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *Manager) swapPath(docID string) string {
	if m.recoveryDir == "" {
		return ""
	}
	return filepath.Join(m.recoveryDir, docID+".swap.json")
}

func (m *Manager) writeSwap(d Document) error {
	path := m.swapPath(d.ID)
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(m.recoveryDir, 0o755); err != nil {
		return fmt.Errorf("create recovery dir: %w", err)
	}
	rec := swapRecord{
		ID:         d.ID,
		Path:       d.Path,
		Title:      d.Title,
		Content:    d.Content,
		LineEnding: d.LineEnding,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	_, err = writeFileAtomic(path, data, 0o600)
	return err
}

func (m *Manager) removeSwap(docID string) {
	path := m.swapPath(docID)
	if path != "" {
		_ = os.Remove(path)
	}
}

func detectAndNormalize(raw []byte) (string, string) {
	if bytes.Contains(raw, []byte("\r\n")) {
		norm := strings.ReplaceAll(string(raw), "\r\n", "\n")
		return "CRLF", norm
	}
	return "LF", string(raw)
}

func encodeLineEndings(content, lineEnding string) []byte {
	if lineEnding == "CRLF" {
		return []byte(strings.ReplaceAll(content, "\n", "\r\n"))
	}
	return []byte(content)
}

func writeFileAtomic(targetPath string, data []byte, perm fs.FileMode) (time.Time, error) {
	dir := filepath.Dir(targetPath)
	tmp, err := os.CreateTemp(dir, ".downright-*.tmp")
	if err != nil {
		return time.Time{}, fmt.Errorf("create temp file in %q: %w", dir, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return time.Time{}, fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return time.Time{}, fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return time.Time{}, fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return time.Time{}, fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return time.Time{}, fmt.Errorf("rename temp file to %q: %w", targetPath, err)
	}
	cleanup = false

	info, err := os.Stat(targetPath)
	if err != nil {
		return time.Now(), nil
	}
	return info.ModTime(), nil
}
