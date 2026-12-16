package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/doc"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenFolderScanSortPruneAndContainment(t *testing.T) {
	svc, root := newIsolatedService(t)
	proj := filepath.Join(root, "project")
	outside := filepath.Join(root, "outside")

	writeTestFile(t, filepath.Join(proj, "README.md"), "# Project README\n")
	writeTestFile(t, filepath.Join(proj, "Architecture.md"), "# Arch\n")
	writeTestFile(t, filepath.Join(proj, "notes.txt"), "plain notes\n")
	writeTestFile(t, filepath.Join(proj, "image.png"), "binary-ish")
	writeTestFile(t, filepath.Join(proj, "docs", "guide.md"), "# Guide\n")
	writeTestFile(t, filepath.Join(proj, "docs", "sub", "deep.markdown"), "# Deep\n")
	writeTestFile(t, filepath.Join(proj, "assets-only", "logo.png"), "not-markdown")
	writeTestFile(t, filepath.Join(proj, ".git", "config"), "ignored")
	writeTestFile(t, filepath.Join(proj, ".hidden.md"), "# Hidden\n")
	writeTestFile(t, filepath.Join(proj, "node_modules", "pkg", "README.md"), "# Ignored\n")
	writeTestFile(t, filepath.Join(proj, "dist", "bundle.md"), "# Ignored\n")
	writeTestFile(t, filepath.Join(outside, "secret.md"), "# Secret Outside\n")

	// Add a symlink inside proj pointing outside (must be ignored by scan & rejected by OpenFolderFile)
	_ = os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(proj, "escape.md"))
	// Add a symlink to a directory inside proj (must be ignored to prevent loops)
	_ = os.Symlink(filepath.Join(proj, "docs"), filepath.Join(proj, "docs-link"))

	tree, err := svc.OpenFolder(proj)
	if err != nil {
		t.Fatalf("OpenFolder failed: %v", err)
	}
	if tree.RootPath != proj || tree.Name != "project" {
		t.Fatalf("unexpected root metadata: %+v", tree)
	}
	if tree.FileCount != 5 {
		t.Fatalf("FileCount = %d, want 5 (Entries=%+v)", tree.FileCount, tree.Entries)
	}

	// Verify dirs first (alphabetical), then files (case-insensitive alphabetical)
	if len(tree.Entries) != 4 {
		t.Fatalf("top-level Entries = %d, want 4: %+v", len(tree.Entries), tree.Entries)
	}
	if !tree.Entries[0].IsDir || tree.Entries[0].Name != "docs" {
		t.Fatalf("expected 'docs' dir first, got %+v", tree.Entries[0])
	}
	if tree.Entries[1].Name != "Architecture.md" || tree.Entries[2].Name != "notes.txt" || tree.Entries[3].Name != "README.md" {
		t.Fatalf("unexpected file sort order: %+v", tree.Entries[1:])
	}
	if tree.Entries[2].Kind != doc.KindPlainText || tree.Entries[3].Kind != doc.KindMarkdown {
		t.Fatalf("unexpected kinds: notes=%q readme=%q", tree.Entries[2].Kind, tree.Entries[3].Kind)
	}

	// PickInitialFolderFile prefers top-level README.md
	if got := PickInitialFolderFile(tree); got != filepath.Join(proj, "README.md") {
		t.Fatalf("PickInitialFolderFile = %q, want README.md", got)
	}

	// OpenFolderFile works inside root and does NOT pollute standalone recent history
	view, err := svc.OpenFolderFile(filepath.Join(proj, "docs", "guide.md"))
	if err != nil {
		t.Fatalf("OpenFolderFile inside root failed: %v", err)
	}
	if view.Document == nil || !strings.Contains(view.Document.Content, "# Guide") {
		t.Fatalf("unexpected folder doc view: %+v", view.Document)
	}
	if recents := svc.RecentFiles(); len(recents) != 0 {
		t.Fatalf("OpenFolderFile should not add to RecentFiles, got %+v", recents)
	}

	// OpenFolderFile rejects paths outside folder root or escaping symlinks
	if _, err := svc.OpenFolderFile(filepath.Join(outside, "secret.md")); err == nil {
		t.Fatal("expected error opening file outside folder root")
	}
	if _, err := svc.OpenFolderFile(filepath.Join(proj, "escape.md")); err == nil {
		t.Fatal("expected error opening symlink pointing outside folder root")
	}
	if _, err := svc.OpenFolderFile(filepath.Join(proj, "..", "outside", "secret.md")); err == nil {
		t.Fatal("expected error opening relative traversal outside folder root")
	}

	// RefreshFolder picks up newly added Markdown file
	writeTestFile(t, filepath.Join(proj, "added.md"), "# Added\n")
	refreshed, err := svc.RefreshFolder()
	if err != nil {
		t.Fatalf("RefreshFolder failed: %v", err)
	}
	if refreshed.FileCount != 6 {
		t.Fatalf("refreshed FileCount = %d, want 6", refreshed.FileCount)
	}

	// CloseFolder clears active folder workspace
	svc.CloseFolder()
	if _, ok := svc.ActiveFolder(); ok {
		t.Fatal("expected ActiveFolder=false after CloseFolder")
	}
	if _, err := svc.RefreshFolder(); err == nil {
		t.Fatal("expected error calling RefreshFolder when closed")
	}
	if _, err := svc.OpenFolderFile(filepath.Join(proj, "README.md")); err == nil {
		t.Fatal("expected error calling OpenFolderFile when folder is closed")
	}
}

func TestPickInitialFolderFileFallbacks(t *testing.T) {
	_, root := newIsolatedService(t)
	nestedOnly := filepath.Join(root, "nested-only")
	writeTestFile(t, filepath.Join(nestedOnly, "notes.txt"), "notes")
	writeTestFile(t, filepath.Join(nestedOnly, "chapters", "ch1.md"), "# Ch1\n")

	tree, err := scanFolderTree(nestedOnly)
	if err != nil {
		t.Fatal(err)
	}
	if got := PickInitialFolderFile(tree); got != filepath.Join(nestedOnly, "chapters", "ch1.md") {
		t.Fatalf("expected nested Markdown file when no top-level Markdown exists, got %q", got)
	}

	txtOnly := filepath.Join(root, "txt-only")
	writeTestFile(t, filepath.Join(txtOnly, "log.txt"), "line1\n")
	treeTxt, err := scanFolderTree(txtOnly)
	if err != nil {
		t.Fatal(err)
	}
	if got := PickInitialFolderFile(treeTxt); got != filepath.Join(txtOnly, "log.txt") {
		t.Fatalf("expected plain text fallback when no Markdown exists, got %q", got)
	}

	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	treeEmpty, err := scanFolderTree(emptyDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := PickInitialFolderFile(treeEmpty); got != "" {
		t.Fatalf("expected empty string on empty folder, got %q", got)
	}
}
