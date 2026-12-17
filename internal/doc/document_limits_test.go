package doc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenFileRejectsOversizedDocumentBeforeReading(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager("", nil)
	defer mgr.CloseAll()

	bigPath := filepath.Join(dir, "huge.md")
	f, err := os.Create(bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxDocumentBytes + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if d, err := mgr.OpenFile(bigPath); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("OpenFile(oversized) = (%+v, %v), want ErrDocumentTooLarge", d, err)
	}

	// Reload must also reject a file that grew past the limit and keep current content.
	smallPath := filepath.Join(dir, "small.md")
	if err := os.WriteFile(smallPath, []byte("# Small\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := mgr.OpenFile(smallPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(smallPath, MaxDocumentBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Reload(d.ID); !errors.Is(err, ErrDocumentTooLarge) {
		t.Fatalf("Reload(oversized) error = %v, want ErrDocumentTooLarge", err)
	}
	current, ok := mgr.Get(d.ID)
	if !ok || current.Content != "# Small\n" {
		t.Fatalf("Reload failure mutated content: ok=%v doc=%+v", ok, current)
	}
}

func TestResolveLocalAssetRejectsOversizedImage(t *testing.T) {
	root := t.TempDir()
	docDir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bigImg := filepath.Join(docDir, "huge.png")
	f, err := os.Create(bigImg)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxAssetBytes + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager("", nil)
	defer mgr.CloseAll()
	d, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.ResolveLocalAsset(d.ID, "huge.png"); !errors.Is(err, ErrAssetTooLarge) {
		t.Fatalf("ResolveLocalAsset(oversized) error = %v, want ErrAssetTooLarge", err)
	}
}
