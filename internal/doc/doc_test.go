package doc

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestOpenSaveCRLFAndPermissions(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	filePath := filepath.Join(dir, "notes.md")

	if err := os.WriteFile(filePath, []byte("# Title\r\nLine 2\r\n"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filePath, 0o750); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()

	d, err := mgr.OpenFile(filePath)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	if d.LineEnding != "CRLF" {
		t.Fatalf("LineEnding = %q, want CRLF", d.LineEnding)
	}
	if d.Content != "# Title\nLine 2\n" {
		t.Fatalf("Content = %q, want LF-normalized", d.Content)
	}
	if d.Dirty || d.IsUntitled || d.Title != "notes.md" {
		t.Fatalf("unexpected metadata: %+v", d)
	}

	// Opening same file returns existing doc
	dDup, err := mgr.OpenFile(filePath)
	if err != nil || dDup.ID != d.ID {
		t.Fatalf("expected existing doc ID %q, got %+v err=%v", d.ID, dDup, err)
	}

	// UpdateContent marks Dirty and writes recovery swap
	updated, err := mgr.UpdateContent(d.ID, "# Title\nEdited line\n")
	if err != nil {
		t.Fatalf("UpdateContent() error = %v", err)
	}
	if !updated.Dirty {
		t.Fatalf("expected Dirty = true after UpdateContent")
	}
	swapFile := filepath.Join(recDir, d.ID+".swap.json")
	if _, err := os.Stat(swapFile); err != nil {
		t.Fatalf("expected recovery swap file %q to exist: %v", swapFile, err)
	}

	// Save preserves CRLF + 0750 perm and removes swap file
	saved, err := mgr.Save(d.ID)
	if err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if saved.Dirty {
		t.Fatalf("expected Dirty = false after Save")
	}
	if _, err := os.Stat(swapFile); !os.IsNotExist(err) {
		t.Fatalf("expected swap file removed after Save, stat err = %v", err)
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "# Title\r\nEdited line\r\n" {
		t.Fatalf("saved bytes = %q, CRLF not preserved", string(raw))
	}
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o750 {
		t.Fatalf("saved perm = %o, want 0750", info.Mode().Perm())
	}
}

func TestUntitledMemorySaveAsReloadAndClose(t *testing.T) {
	dir := t.TempDir()
	recDir := filepath.Join(dir, "recovery")
	mgr := NewManager(recDir, nil)
	defer mgr.CloseAll()

	mem := mgr.OpenMemory("Welcome.md", "Hello memory")
	if mem.IsUntitled || mem.Path != "" {
		t.Fatalf("unexpected OpenMemory doc: %+v", mem)
	}

	unt := mgr.CreateUntitled()
	if !unt.IsUntitled || !strings.HasPrefix(unt.Title, "Untitled-") {
		t.Fatalf("unexpected CreateUntitled doc: %+v", unt)
	}

	if _, err := mgr.Save(unt.ID); err != ErrNoPath {
		t.Fatalf("Save on untitled error = %v, want ErrNoPath", err)
	}

	if _, err := mgr.UpdateContent(unt.ID, "Draft text"); err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(dir, "sub", "saved.md")
	saved, err := mgr.SaveAs(unt.ID, dest)
	if err != nil {
		t.Fatalf("SaveAs() error = %v", err)
	}
	if saved.IsUntitled || saved.Dirty || saved.Title != "saved.md" {
		t.Fatalf("unexpected SaveAs doc: %+v", saved)
	}

	// Modify on disk and Reload
	if err := os.WriteFile(saved.Path, []byte("Disk update"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := mgr.Reload(saved.ID)
	if err != nil {
		t.Fatalf("Reload() error = %v", err)
	}
	if reloaded.Content != "Disk update" || reloaded.Dirty {
		t.Fatalf("unexpected Reload doc: %+v", reloaded)
	}

	// List & Get
	if got, ok := mgr.Get(saved.ID); !ok || got.Content != "Disk update" {
		t.Fatalf("Get failed: ok=%v doc=%+v", ok, got)
	}
	if list := mgr.List(); len(list) != 2 {
		t.Fatalf("List len = %d, want 2", len(list))
	}

	// Update again then Close should remove swap
	if _, err := mgr.UpdateContent(saved.ID, "Dirty before close"); err != nil {
		t.Fatal(err)
	}
	swapFile := filepath.Join(recDir, saved.ID+".swap.json")
	if _, err := os.Stat(swapFile); err != nil {
		t.Fatalf("swap missing before Close: %v", err)
	}
	if err := mgr.Close(saved.ID); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if _, err := os.Stat(swapFile); !os.IsNotExist(err) {
		t.Fatalf("swap survived Close: %v", err)
	}
}

func TestResolveLocalAssetSecurity(t *testing.T) {
	root := t.TempDir()
	docDir := filepath.Join(root, "workspace")
	assetsDir := filepath.Join(docDir, "assets")
	outsideDir := filepath.Join(root, "outside")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	mdPath := filepath.Join(docDir, "readme.md")
	imgPath := filepath.Join(assetsDir, "diagram.png")
	secretPath := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(mdPath, []byte("# Hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imgPath, []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secretPath, []byte("TOP SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Symlink escape inside docDir pointing to outside secret
	symlinkEscape := filepath.Join(docDir, "escape.txt")
	if err := os.Symlink(secretPath, symlinkEscape); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager("", nil)
	defer mgr.CloseAll()

	d, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	// Valid relative paths
	resolved, err := mgr.ResolveLocalAsset(d.ID, "./assets/diagram.png")
	if err != nil {
		t.Fatalf("valid relative asset failed: %v", err)
	}
	expectedReal, _ := filepath.EvalSymlinks(imgPath)
	if resolved != expectedReal {
		t.Fatalf("resolved = %q, want %q", resolved, expectedReal)
	}

	// Reject escapes, traversal, absolute paths, directories, null bytes
	badPaths := []string{
		"",
		"../outside/secret.txt",
		"assets/../../outside/secret.txt",
		secretPath,
		"/etc/passwd",
		`C:\Windows\System32\drivers\etc\hosts`,
		"escape.txt",
		"assets",
		"assets/diagram.png\x00.txt",
	}
	for _, bad := range badPaths {
		if got, err := mgr.ResolveLocalAsset(d.ID, bad); err == nil {
			t.Errorf("ResolveLocalAsset(%q) unexpectedly succeeded with %q", bad, got)
		}
	}
}

func TestResolveLocalAssetPercentEncodingAndFragments(t *testing.T) {
	root := t.TempDir()
	docDir := filepath.Join(root, "Rolemaster 2nd - Sea Law")
	imgDir := filepath.Join(docDir, "maps and illustrations")
	outsideDir := filepath.Join(root, "outside")
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}

	mdPath := filepath.Join(docDir, "Sea Law.md")
	if err := os.WriteFile(mdPath, []byte("# Sea Law\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "secret.txt"), []byte("SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	files := []string{
		"illustration-p006-1.jpg",
		"plate #1.jpg",
		"C++_chart.png",
		"100%_chart.png",
	}
	for _, fn := range files {
		if err := os.WriteFile(filepath.Join(imgDir, fn), []byte("IMG-"+fn), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(docDir, "literal%20name.png"), []byte("LITERAL"), 0o644); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager("", nil)
	defer mgr.CloseAll()

	d, err := mgr.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	okCases := []struct {
		rel      string
		wantPath string
	}{
		{"maps%20and%20illustrations/illustration-p006-1.jpg", filepath.Join(imgDir, "illustration-p006-1.jpg")},
		{"maps%20and%20illustrations/plate%20%231.jpg?v=2#top", filepath.Join(imgDir, "plate #1.jpg")},
		{"maps%20and%20illustrations/C++_chart.png", filepath.Join(imgDir, "C++_chart.png")},
		{"maps%20and%20illustrations/100%_chart.png", filepath.Join(imgDir, "100%_chart.png")},
		{"literal%20name.png", filepath.Join(docDir, "literal%20name.png")},
	}
	for _, tc := range okCases {
		got, err := mgr.ResolveLocalAsset(d.ID, tc.rel)
		if err != nil {
			t.Fatalf("ResolveLocalAsset(%q) failed: %v", tc.rel, err)
		}
		wantReal, _ := filepath.EvalSymlinks(tc.wantPath)
		if got != wantReal {
			t.Fatalf("ResolveLocalAsset(%q) = %q, want %q", tc.rel, got, wantReal)
		}
	}

	unsafeCases := []string{
		"..%2Foutside/secret.txt",
		"%2e%2e/%2e%2e/outside/secret.txt",
		`%2e%2e%5coutside%5csecret.txt`,
		"%2fetc%2fpasswd",
		`C%3A%5CWindows%5Cwin.ini`,
		"maps%20and%20illustrations/illustration%00-p006-1.jpg",
		"?onlyquery",
		"#onlyfrag",
	}
	for _, bad := range unsafeCases {
		got, err := mgr.ResolveLocalAsset(d.ID, bad)
		if !errors.Is(err, ErrUnsafeAssetPath) {
			t.Errorf("ResolveLocalAsset(%q) = (%q, %v), want ErrUnsafeAssetPath", bad, got, err)
		}
	}
}

func TestExternalChangeWatcher(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "watched.md")
	if err := os.WriteFile(filePath, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var events []string
	mgr := NewManager("", func(docID string) {
		mu.Lock()
		events = append(events, docID)
		mu.Unlock()
	})
	defer mgr.CloseAll()

	d, err := mgr.OpenFile(filePath)
	if err != nil {
		t.Fatal(err)
	}

	// Own Save should NOT trigger onExternalChange
	if _, err := mgr.UpdateContent(d.ID, "v2 internal"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.Save(d.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	internalEvents := len(events)
	mu.Unlock()
	if internalEvents != 0 {
		t.Fatalf("internal Save triggered %d external change events", internalEvents)
	}

	// Wait past ignoreUntil window, then simulate external write
	time.Sleep(350 * time.Millisecond)
	if err := os.WriteFile(filePath, []byte("v3 external"), 0o644); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		count := len(events)
		mu.Unlock()
		if count > 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("expected external file change notification within timeout")
}
