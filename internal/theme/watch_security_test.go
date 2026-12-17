package theme

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestThemeManagerSurfacesReloadAndWatchErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr := NewManager(dir)
	if len(mgr.List()) != 4 {
		t.Fatalf("built-in themes should still load, got %d", len(mgr.List()))
	}
	if mgr.LastError() == nil || !strings.Contains(mgr.LastError().Error(), "broken.json") {
		t.Fatalf("LastError() = %v, want broken.json error", mgr.LastError())
	}

	var got error
	mgr.SetErrorHandler(func(err error) { got = err })
	if got == nil || !strings.Contains(got.Error(), "broken.json") {
		t.Fatalf("error handler did not receive recorded error: %v", got)
	}

	// A userDir that is a regular file surfaces both Reload and Watch startup errors.
	fileDir := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(fileDir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mgr2 := NewManager(fileDir)
	if mgr2.LastError() == nil {
		t.Fatal("expected LastError for unreadable themes dir")
	}
	var handled []error
	mgr2.SetErrorHandler(func(err error) { handled = append(handled, err) })
	before := len(handled)
	if err := mgr2.Watch(context.Background(), nil); err == nil {
		t.Fatal("Watch with file userDir should return error")
	}
	if len(handled) <= before {
		t.Fatalf("Watch startup error was not surfaced to handler (calls=%d)", len(handled))
	}
}

func TestThemeWatchCancelAndWaitDeterministic(t *testing.T) {
	mgr := NewManager(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	if err := mgr.Watch(ctx, nil); err != nil {
		t.Fatalf("Watch() error = %v", err)
	}
	cancel()

	done := make(chan struct{})
	go func() {
		mgr.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("theme watcher goroutine did not exit after context cancellation")
	}
}
