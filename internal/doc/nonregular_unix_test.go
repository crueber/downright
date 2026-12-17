//go:build unix

package doc

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestNonRegularFilesRejectedWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager("", nil)
	defer mgr.CloseAll()

	fifoDoc := filepath.Join(dir, "pipe.md")
	if err := syscall.Mkfifo(fifoDoc, 0o600); err != nil {
		t.Skipf("mkfifo unsupported: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := mgr.OpenFile(fifoDoc)
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, ErrUnsupportedFileType) {
			t.Fatalf("OpenFile(FIFO) error = %v, want ErrUnsupportedFileType", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("OpenFile blocked on FIFO instead of rejecting non-regular file")
	}

	docDir := filepath.Join(dir, "workspace")
	if err := os.MkdirAll(docDir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath := filepath.Join(docDir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fifoAsset := filepath.Join(docDir, "pipe.png")
	if err := syscall.Mkfifo(fifoAsset, 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	assetDone := make(chan error, 1)
	go func() {
		_, err := mgr.ResolveLocalAsset(d.ID, "pipe.png")
		assetDone <- err
	}()
	select {
	case err := <-assetDone:
		if !errors.Is(err, ErrUnsafeAssetPath) {
			t.Fatalf("ResolveLocalAsset(FIFO) error = %v, want ErrUnsafeAssetPath", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ResolveLocalAsset blocked on FIFO instead of rejecting non-regular file")
	}
}
