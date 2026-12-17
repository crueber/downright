package ops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderScanSkipsSymlinkedDirectoryEscapes(t *testing.T) {
	svc, root := newIsolatedService(t)
	proj := filepath.Join(root, "project")
	outside := filepath.Join(root, "outside")

	writeTestFile(t, filepath.Join(proj, "README.md"), "# Project\n")
	writeTestFile(t, filepath.Join(proj, "docs", "guide.md"), "# Guide\n")
	writeTestFile(t, filepath.Join(outside, "secret.md"), "# Outside Secret\n")

	// Symlinked directories escaping the canonical root must never be traversed.
	if err := os.Symlink(outside, filepath.Join(proj, "escape-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(proj, "docs", "nested-escape")); err != nil {
		t.Fatal(err)
	}
	// Symlinked directory loop to the root itself must be skipped.
	if err := os.Symlink(proj, filepath.Join(proj, "loop")); err != nil {
		t.Fatal(err)
	}

	tree, err := svc.OpenFolder(proj)
	if err != nil {
		t.Fatalf("OpenFolder failed: %v", err)
	}
	if tree.FileCount != 2 {
		t.Fatalf("FileCount = %d, want 2 (symlink dirs must be skipped): %+v", tree.FileCount, tree.Entries)
	}
	var walk func(nodes []FolderNode)
	walk = func(nodes []FolderNode) {
		for _, n := range nodes {
			if strings.Contains(n.Path, "outside") || strings.Contains(n.Name, "secret") {
				t.Errorf("outside symlink directory content leaked into tree: %+v", n)
			}
			canonical, err := filepath.EvalSymlinks(n.Path)
			if err != nil {
				t.Errorf("node path %q could not resolve: %v", n.Path, err)
				continue
			}
			if !isWithinRoot(proj, canonical) {
				t.Errorf("node path %q resolved outside root %q", n.Path, proj)
			}
			walk(n.Children)
		}
	}
	walk(tree.Entries)
}
