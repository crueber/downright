package ops

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/crueber/downright/internal/doc"
)

func TestServiceStartupRestoresSwapsAndCleansUpOnSaveDiscard(t *testing.T) {
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	cfgPath := filepath.Join(root, "config.toml")
	themesDir := filepath.Join(root, "themes")
	recDir := filepath.Join(root, "recovery")

	newSvc := func() *Service {
		svc, err := NewService(ServiceOptions{
			ConfigPath:     cfgPath,
			ThemesDir:      themesDir,
			RecoveryDir:    recDir,
			ExecutablePath: "/Applications/Downright.app/Contents/MacOS/Downright",
			SkipRestart:    true,
		})
		if err != nil {
			t.Fatalf("NewService failed: %v", err)
		}
		t.Cleanup(func() { _ = svc.Close() })
		return svc
	}

	diskPath := filepath.Join(root, "notes.md")
	if err := os.WriteFile(diskPath, []byte("# Original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc1 := newSvc()
	diskView, err := svc1.OpenFile(diskPath)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	if _, err := svc1.UpdateDocument(diskView.Document.ID, "# Unsaved recovery edit\n"); err != nil {
		t.Fatal(err)
	}
	untView, err := svc1.CreateUntitled()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc1.UpdateDocument(untView.Document.ID, "# Recovered untitled draft\n"); err != nil {
		t.Fatal(err)
	}
	if err := svc1.FlushAllSwaps(); err != nil {
		t.Fatalf("FlushAllSwaps failed: %v", err)
	}
	diskSwap := filepath.Join(recDir, diskView.Document.ID+".swap.json")
	untSwap := filepath.Join(recDir, untView.Document.ID+".swap.json")
	for _, p := range []string{diskSwap, untSwap} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected swap file %q before restart: %v", p, err)
		}
	}
	if err := svc1.Close(); err != nil {
		t.Fatalf("svc1.Close failed: %v", err)
	}

	svc2 := newSvc()
	boot := svc2.Bootstrap()
	if boot.RecoveredCount != 2 || len(boot.RecoveryWarnings) != 0 {
		t.Fatalf("Bootstrap recovery state = count %d warnings %v, want 2/empty", boot.RecoveredCount, boot.RecoveryWarnings)
	}
	if len(boot.Documents) != 2 {
		t.Fatalf("Bootstrap documents = %+v, want 2 recovered", boot.Documents)
	}
	var gotDisk, gotUnt *doc.Document
	for _, d := range boot.Documents {
		switch d.ID {
		case diskView.Document.ID:
			gotDisk = d
		case untView.Document.ID:
			gotUnt = d
		}
	}
	if gotDisk == nil || !gotDisk.Dirty || gotDisk.IsUntitled || gotDisk.Content != "# Unsaved recovery edit\n" || gotDisk.Path != diskPath {
		t.Fatalf("unexpected restored disk doc: %+v", gotDisk)
	}
	if gotUnt == nil || !gotUnt.Dirty || !gotUnt.IsUntitled || gotUnt.Content != "# Recovered untitled draft\n" {
		t.Fatalf("unexpected restored untitled doc: %+v", gotUnt)
	}
	if !svc2.HasDirtyDocuments() || len(svc2.DirtyDocuments()) != 2 {
		t.Fatalf("expected 2 dirty documents after restore")
	}

	saved, err := svc2.SaveDocument(gotDisk.ID)
	if err != nil {
		t.Fatalf("SaveDocument restored doc failed: %v", err)
	}
	if saved.Dirty || saved.Content != "# Unsaved recovery edit\n" {
		t.Fatalf("unexpected saved doc: %+v", saved)
	}
	if _, err := os.Stat(diskSwap); !os.IsNotExist(err) {
		t.Fatalf("disk swap survived SaveDocument: %v", err)
	}
	raw, err := os.ReadFile(diskPath)
	if err != nil || string(raw) != "# Unsaved recovery edit\n" {
		t.Fatalf("disk after SaveDocument = %q err=%v", raw, err)
	}

	if err := svc2.DiscardDirtyDocuments(); err != nil {
		t.Fatalf("DiscardDirtyDocuments failed: %v", err)
	}
	if svc2.HasDirtyDocuments() {
		t.Fatal("expected no dirty docs after DiscardDirtyDocuments")
	}
	if _, err := os.Stat(untSwap); !os.IsNotExist(err) {
		t.Fatalf("untitled swap survived DiscardDirtyDocuments: %v", err)
	}
	remaining := svc2.Bootstrap().Documents
	if len(remaining) != 1 || remaining[0].ID != gotDisk.ID || remaining[0].Dirty {
		t.Fatalf("unexpected remaining docs after discard: %+v", remaining)
	}
}

func TestServiceStartupSurfacesRecoveryWarningsWithoutDeletingCorruptSwap(t *testing.T) {
	root := t.TempDir()
	recDir := filepath.Join(root, "recovery")
	if err := os.MkdirAll(recDir, 0o700); err != nil {
		t.Fatal(err)
	}
	corruptPath := filepath.Join(recDir, "doc-1.swap.json")
	corruptData := []byte("{corrupt swap")
	if err := os.WriteFile(corruptPath, corruptData, 0o600); err != nil {
		t.Fatal(err)
	}

	svc, err := NewService(ServiceOptions{
		ConfigPath:     filepath.Join(root, "config.toml"),
		ThemesDir:      filepath.Join(root, "themes"),
		RecoveryDir:    recDir,
		ExecutablePath: "/Applications/Downright.app/Contents/MacOS/Downright",
		SkipRestart:    true,
	})
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}
	defer func() { _ = svc.Close() }()

	boot := svc.Bootstrap()
	if boot.RecoveredCount != 0 || len(boot.RecoveryWarnings) == 0 || len(svc.RecoveryWarnings()) == 0 {
		t.Fatalf("expected recovery warning, got count=%d warnings=%v", boot.RecoveredCount, boot.RecoveryWarnings)
	}
	data, err := os.ReadFile(corruptPath)
	if err != nil {
		t.Fatalf("corrupt swap was deleted: %v", err)
	}
	if string(data) != string(corruptData) {
		t.Fatalf("corrupt swap content changed: %q", data)
	}
}
