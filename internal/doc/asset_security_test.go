package doc

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveLocalAsset_RestrictsToRegularRasterImages(t *testing.T) {
	root := t.TempDir()
	docDir := filepath.Join(root, "workspace")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"pic.png":    "PNG",
		"photo.jpg":  "JPG",
		"secret.txt": "TOP SECRET",
		"page.html":  "<script>alert(1)</script>",
		"vector.svg": "<svg onload=alert(1)/>",
		"data.json":  "{}",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(docDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// A .png-named symlink to a non-image target must be rejected by the resolved type.
	if err := os.Symlink(filepath.Join(docDir, "secret.txt"), filepath.Join(docDir, "disguised.png")); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager("", nil)
	defer mgr.CloseAll()
	d, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	for _, allowed := range []string{"pic.png", "photo.jpg", "vector.svg"} {
		resolved, err := mgr.ResolveLocalAsset(d.ID, allowed)
		if err != nil {
			t.Errorf("ResolveLocalAsset(%q) failed for allowed image: %v", allowed, err)
			continue
		}
		f, info, err := OpenValidatedAsset(resolved)
		if err != nil {
			t.Errorf("OpenValidatedAsset(%q) failed: %v", allowed, err)
			continue
		}
		_ = f.Close()
		if info.Size() == 0 {
			t.Errorf("OpenValidatedAsset(%q) returned empty size", allowed)
		}
	}
	if f, _, err := OpenValidatedAsset(filepath.Join(docDir, "disguised.png")); err == nil {
		_ = f.Close()
		t.Errorf("OpenValidatedAsset(disguised.png symlink) unexpectedly succeeded")
	} else if !errors.Is(err, ErrUnsafeAssetPath) {
		t.Errorf("OpenValidatedAsset(disguised.png) error = %v, want ErrUnsafeAssetPath", err)
	}
	for _, rejected := range []string{"secret.txt", "page.html", "data.json", "disguised.png"} {
		got, err := mgr.ResolveLocalAsset(d.ID, rejected)
		if err == nil {
			t.Errorf("ResolveLocalAsset(%q) unexpectedly succeeded with %q", rejected, got)
			continue
		}
		if !errors.Is(err, ErrUnsafeAssetPath) {
			t.Errorf("ResolveLocalAsset(%q) error = %v, want ErrUnsafeAssetPath", rejected, err)
		}
	}
}
