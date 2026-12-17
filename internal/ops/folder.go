package ops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/crueber/downright/internal/doc"
)

const (
	maxFolderDepth   = 12
	maxFolderEntries = 2500
)

// FolderNode represents a single directory or openable file inside an opened folder workspace.
type FolderNode struct {
	Name     string           `json:"name"`
	Path     string           `json:"path"`
	RelPath  string           `json:"relPath"`
	IsDir    bool             `json:"isDir"`
	Kind     doc.DocumentKind `json:"kind,omitempty"`
	Children []FolderNode     `json:"children,omitempty"`
}

// FolderTree describes the filtered directory tree for an opened folder workspace.
type FolderTree struct {
	RootPath  string       `json:"rootPath"`
	Name      string       `json:"name"`
	Entries   []FolderNode `json:"entries"`
	FileCount int          `json:"fileCount"`
	Truncated bool         `json:"truncated,omitempty"`
}

// OpenFolder validates dirPath, activates it as the current folder workspace root,
// and returns the filtered tree of Markdown and plain-text files.
func (s *Service) OpenFolder(dirPath string) (FolderTree, error) {
	canonicalRoot, err := resolveDirectoryRoot(dirPath)
	if err != nil {
		return FolderTree{}, err
	}
	tree, err := scanFolderTree(canonicalRoot)
	if err != nil {
		return FolderTree{}, err
	}

	s.mu.Lock()
	s.folderRoot = canonicalRoot
	s.mu.Unlock()
	return tree, nil
}

// RefreshFolder rescans the currently active folder workspace root.
func (s *Service) RefreshFolder() (FolderTree, error) {
	s.mu.RLock()
	root := s.folderRoot
	s.mu.RUnlock()
	if root == "" {
		return FolderTree{}, errors.New("ops: no folder workspace is currently open")
	}
	return scanFolderTree(root)
}

// CloseFolder clears the active folder workspace root.
func (s *Service) CloseFolder() {
	s.mu.Lock()
	s.folderRoot = ""
	s.mu.Unlock()
}

// ActiveFolder rescans and returns the active folder tree if a folder workspace is open.
func (s *Service) ActiveFolder() (FolderTree, bool) {
	s.mu.RLock()
	root := s.folderRoot
	s.mu.RUnlock()
	if root == "" {
		return FolderTree{}, false
	}
	tree, err := scanFolderTree(root)
	if err != nil {
		return FolderTree{}, false
	}
	return tree, true
}

// OpenFolderFile opens a file belonging to the active folder workspace without
// recording it in standalone recent-files history.
func (s *Service) OpenFolderFile(filePath string) (DocumentView, error) {
	s.mu.RLock()
	root := s.folderRoot
	s.mu.RUnlock()
	if root == "" {
		return DocumentView{}, errors.New("ops: no folder workspace is currently open")
	}

	trimmed := strings.TrimSpace(filePath)
	if trimmed == "" {
		return DocumentView{}, errors.New("ops: empty folder file path")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return DocumentView{}, fmt.Errorf("ops: resolve path %q: %w", filePath, err)
	}
	canonicalFile, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return DocumentView{}, fmt.Errorf("ops: resolve file %q: %w", filePath, err)
	}
	if !isWithinRoot(root, canonicalFile) {
		return DocumentView{}, fmt.Errorf("ops: path %q is outside active folder %q", filePath, root)
	}
	return s.openFile(canonicalFile, false)
}

// PickInitialFolderFile selects the default document to display when opening a folder:
// top-level README.md (case-insensitive), else first top-level Markdown file,
// else first nested Markdown file depth-first, else first plain-text file, else "".
func PickInitialFolderFile(tree FolderTree) string {
	for _, n := range tree.Entries {
		if !n.IsDir && n.Kind == doc.KindMarkdown && strings.EqualFold(n.Name, "README.md") {
			return n.Path
		}
	}
	for _, n := range tree.Entries {
		if !n.IsDir && n.Kind == doc.KindMarkdown {
			return n.Path
		}
	}
	if firstMD := findFirstFolderFile(tree.Entries, doc.KindMarkdown); firstMD != "" {
		return firstMD
	}
	return findFirstFolderFile(tree.Entries, "")
}

func findFirstFolderFile(nodes []FolderNode, wantKind doc.DocumentKind) string {
	for _, n := range nodes {
		if !n.IsDir {
			if wantKind == "" || n.Kind == wantKind {
				return n.Path
			}
			continue
		}
		if match := findFirstFolderFile(n.Children, wantKind); match != "" {
			return match
		}
	}
	return ""
}

func resolveDirectoryRoot(dirPath string) (string, error) {
	trimmed := strings.TrimSpace(dirPath)
	if trimmed == "" {
		return "", errors.New("ops: empty folder path")
	}
	absPath, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("ops: resolve folder path %q: %w", dirPath, err)
	}
	canonicalRoot, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return "", fmt.Errorf("ops: resolve folder %q: %w", dirPath, err)
	}
	info, err := os.Stat(canonicalRoot)
	if err != nil {
		return "", fmt.Errorf("ops: stat folder %q: %w", dirPath, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("ops: %q is not a directory", dirPath)
	}
	return canonicalRoot, nil
}

func isWithinRoot(canonicalRoot, canonicalTarget string) bool {
	if canonicalRoot == "" || canonicalTarget == "" {
		return false
	}
	rel, err := filepath.Rel(canonicalRoot, canonicalTarget)
	if err != nil {
		return false
	}
	if rel == "." || rel == "" || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func shouldSkipFolderDir(name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	switch strings.ToLower(name) {
	case "node_modules", "dist", "build", "target", "vendor", "__pycache__", "venv":
		return true
	default:
		return false
	}
}

func classifyFolderFilename(name string) (doc.DocumentKind, bool) {
	if strings.HasPrefix(name, ".") {
		return "", false
	}
	if doc.IsMarkdownPath(name) {
		return doc.KindMarkdown, true
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".txt", ".text", ".log":
		return doc.KindPlainText, true
	default:
		return "", false
	}
}

type folderScanState struct {
	root      string
	entries   int
	files     int
	truncated bool
}

func resolveContainedDir(root, dirPath string) (string, bool) {
	resolved, err := filepath.EvalSymlinks(dirPath)
	if err != nil || !isWithinRoot(root, resolved) {
		return "", false
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return resolved, true
}

func scanFolderTree(canonicalRoot string) (FolderTree, error) {
	if resolvedRoot, err := filepath.EvalSymlinks(canonicalRoot); err == nil {
		canonicalRoot = resolvedRoot
	}
	info, err := os.Stat(canonicalRoot)
	if err != nil {
		return FolderTree{}, fmt.Errorf("ops: stat folder %q: %w", canonicalRoot, err)
	}
	if !info.IsDir() {
		return FolderTree{}, fmt.Errorf("ops: %q is not a directory", canonicalRoot)
	}

	state := &folderScanState{root: canonicalRoot}
	children, err := scanFolderDir(state, canonicalRoot, "", 0)
	if err != nil {
		return FolderTree{}, err
	}
	name := filepath.Base(canonicalRoot)
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = canonicalRoot
	}
	if children == nil {
		children = []FolderNode{}
	}
	return FolderTree{
		RootPath:  canonicalRoot,
		Name:      name,
		Entries:   children,
		FileCount: state.files,
		Truncated: state.truncated,
	}, nil
}

func scanFolderDir(state *folderScanState, dirPath, relPrefix string, depth int) ([]FolderNode, error) {
	if depth >= maxFolderDepth {
		return nil, nil
	}
	if depth > 0 {
		contained, ok := resolveContainedDir(state.root, dirPath)
		if !ok {
			return nil, nil
		}
		dirPath = contained
	}
	dirEntries, err := os.ReadDir(dirPath)
	if err != nil {
		if depth == 0 {
			return nil, fmt.Errorf("ops: read folder %q: %w", dirPath, err)
		}
		return nil, nil
	}

	var dirs []FolderNode
	var files []FolderNode

	for _, entry := range dirEntries {
		if state.entries >= maxFolderEntries {
			state.truncated = true
			break
		}
		name := entry.Name()
		fullPath := filepath.Join(dirPath, name)
		relPath := filepath.ToSlash(filepath.Join(relPrefix, name))
		if relPrefix == "" {
			relPath = name
		}

		isSymlink := entry.Type()&os.ModeSymlink != 0
		// Never trust DirEntry.IsDir() alone: resolve each directory and verify it stays
		// strictly inside the canonical root before recursing (skipping symlink escapes).
		// Re-checking at scanFolderDir entry also mitigates directory-swap races.
		if entry.IsDir() {
			if shouldSkipFolderDir(name) {
				continue
			}
			containedDir, ok := resolveContainedDir(state.root, fullPath)
			if !ok {
				continue
			}
			state.entries++
			subChildren, err := scanFolderDir(state, containedDir, relPath, depth+1)
			if err != nil {
				continue
			}
			if len(subChildren) == 0 {
				continue
			}
			dirs = append(dirs, FolderNode{
				Name:     name,
				Path:     containedDir,
				RelPath:  relPath,
				IsDir:    true,
				Children: subChildren,
			})
			continue
		}

		// Never follow symlinked directories; symlinked files must resolve strictly inside canonicalRoot.
		if isSymlink {
			if shouldSkipFolderDir(name) {
				continue
			}
			resolved, err := filepath.EvalSymlinks(fullPath)
			if err != nil || !isWithinRoot(state.root, resolved) {
				continue
			}
			targetInfo, err := os.Stat(resolved)
			if err != nil || targetInfo.IsDir() {
				continue
			}
			kind, ok := classifyFolderFilename(name)
			if !ok {
				continue
			}
			state.entries++
			state.files++
			files = append(files, FolderNode{
				Name:    name,
				Path:    resolved,
				RelPath: relPath,
				IsDir:   false,
				Kind:    kind,
			})
			continue
		}

		kind, ok := classifyFolderFilename(name)
		if !ok {
			continue
		}
		state.entries++
		state.files++
		files = append(files, FolderNode{
			Name:    name,
			Path:    fullPath,
			RelPath: relPath,
			IsDir:   false,
			Kind:    kind,
		})
	}

	sortFolderNodes(dirs)
	sortFolderNodes(files)

	out := make([]FolderNode, 0, len(dirs)+len(files))
	out = append(out, dirs...)
	out = append(out, files...)
	return out, nil
}

func sortFolderNodes(nodes []FolderNode) {
	sort.Slice(nodes, func(i, j int) bool {
		li := strings.ToLower(nodes[i].Name)
		lj := strings.ToLower(nodes[j].Name)
		if li != lj {
			return li < lj
		}
		return nodes[i].Name < nodes[j].Name
	})
}
