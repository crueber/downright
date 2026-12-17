package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/ops"
)

func TestGetInitialStateIncludesRecoveredDirtyTabs(t *testing.T) {
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	cfgPath := filepath.Join(root, "config.toml")
	recentPath := filepath.Join(root, "recent.json")
	themesDir := filepath.Join(root, "themes")
	recDir := filepath.Join(root, "recovery")

	newSession := func() (*AppService, *ops.Service) {
		svc, err := ops.NewService(ops.ServiceOptions{
			ConfigPath:  cfgPath,
			RecentPath:  recentPath,
			ThemesDir:   themesDir,
			RecoveryDir: recDir,
			SkipRestart: true,
		})
		if err != nil {
			t.Fatalf("ops.NewService failed: %v", err)
		}
		t.Cleanup(func() { _ = svc.Close() })
		return NewAppService(svc), svc
	}

	diskPath := filepath.Join(root, "recovered.md")
	if err := os.WriteFile(diskPath, []byte("# Original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, svc1 := newSession()
	diskView, err := svc1.OpenFile(diskPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc1.UpdateDocument(diskView.Document.ID, "# Recovered disk edit\n"); err != nil {
		t.Fatal(err)
	}
	untView, err := svc1.CreateUntitled()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc1.UpdateDocument(untView.Document.ID, "# Recovered untitled\n"); err != nil {
		t.Fatal(err)
	}
	if err := svc1.FlushAllSwaps(); err != nil {
		t.Fatalf("FlushAllSwaps failed: %v", err)
	}
	if err := svc1.Close(); err != nil {
		t.Fatalf("svc1.Close failed: %v", err)
	}

	app2, svc2 := newSession()
	state := app2.GetInitialState()
	if len(state.Tabs) != 2 {
		t.Fatalf("GetInitialState tabs = %+v, want 2 recovered tabs", state.Tabs)
	}
	if state.RecoveredCount != 2 {
		t.Fatalf("RecoveredCount = %d, want 2", state.RecoveredCount)
	}
	if state.ActiveTab == "" || state.ActiveTab != state.Tabs[0].ID {
		t.Fatalf("ActiveTab = %q, want first recovered tab %q", state.ActiveTab, state.Tabs[0].ID)
	}
	if !strings.Contains(state.StartupNotice, "Recovered 2") {
		t.Fatalf("StartupNotice = %q, want recovered document notice", state.StartupNotice)
	}
	var sawDisk, sawUnt bool
	for _, tab := range state.Tabs {
		if !tab.Dirty || tab.LastRender == nil {
			t.Fatalf("recovered tab not dirty/rendered: %+v", tab)
		}
		switch tab.ID {
		case diskView.Document.ID:
			sawDisk = true
			if tab.Path != diskPath || tab.Title != "recovered.md" || tab.Content != "# Recovered disk edit\n" {
				t.Fatalf("unexpected recovered disk tab: %+v", tab)
			}
		case untView.Document.ID:
			sawUnt = true
			if tab.Path != "" || tab.Title != untView.Document.Title || tab.Content != "# Recovered untitled\n" {
				t.Fatalf("unexpected recovered untitled tab: %+v", tab)
			}
		}
	}
	if !sawDisk || !sawUnt {
		t.Fatalf("missing recovered tabs: disk=%v untitled=%v tabs=%+v", sawDisk, sawUnt, state.Tabs)
	}

	fresh, err := app2.NewDocument()
	if err != nil {
		t.Fatalf("NewDocument failed: %v", err)
	}
	if fresh.ID == diskView.Document.ID || fresh.ID == untView.Document.ID || fresh.ID != "doc-3" {
		t.Fatalf("new document ID = %q, want doc-3 after recovered doc-1/doc-2", fresh.ID)
	}
	if svc2.RecoveredCount() != 2 {
		t.Fatalf("svc2.RecoveredCount = %d, want 2", svc2.RecoveredCount())
	}

	// Second window must not replay one-time startup/recovery notices.
	stateSecondWindow := app2.GetInitialState()
	if stateSecondWindow.StartupNotice != "" {
		t.Fatalf("second GetInitialState replayed StartupNotice: %q", stateSecondWindow.StartupNotice)
	}
}

func TestGetInitialStateActivatesExplicitOrFolderTabOverRecoveredTabs(t *testing.T) {
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	cfgPath := filepath.Join(root, "config.toml")
	recentPath := filepath.Join(root, "recent.json")
	themesDir := filepath.Join(root, "themes")
	recDir := filepath.Join(root, "recovery")

	oldPath := filepath.Join(root, "old-recovered.md")
	newPath := filepath.Join(root, "launched.md")
	if err := os.WriteFile(oldPath, []byte("# Old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte("# Launched\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc1, err := ops.NewService(ops.ServiceOptions{
		ConfigPath:  cfgPath,
		RecentPath:  recentPath,
		ThemesDir:   themesDir,
		RecoveryDir: recDir,
		SkipRestart: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	v1, err := svc1.OpenFile(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc1.UpdateDocument(v1.Document.ID, "# Unsaved Draft\n"); err != nil {
		t.Fatal(err)
	}
	if err := svc1.FlushAllSwaps(); err != nil {
		t.Fatal(err)
	}
	_ = svc1.Close()

	// Modify disk file after swap write so ExternalModified triggers too.
	if err := os.WriteFile(oldPath, []byte("# Modified On Disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	svc2, err := ops.NewService(ops.ServiceOptions{
		ConfigPath:  cfgPath,
		RecentPath:  recentPath,
		ThemesDir:   themesDir,
		RecoveryDir: recDir,
		SkipRestart: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = svc2.Close() }()

	handled, preferredID, _ := openStartupTargetsDetail(svc2, LaunchOptions{Files: []string{newPath}})
	if !handled || preferredID == "" {
		t.Fatalf("expected launched file to open: handled=%v preferredID=%q", handled, preferredID)
	}
	app2 := NewAppService(svc2)
	app2.SetSkipDefaultRecent(handled)
	app2.SetPreferredActiveTab(preferredID)
	state := app2.GetInitialState()
	if state.ActiveTab != preferredID {
		t.Fatalf("ActiveTab = %q, want launched file %q instead of recovered tab", state.ActiveTab, preferredID)
	}
	var foundExternal bool
	for _, tab := range state.Tabs {
		if tab.Path == oldPath && tab.ExternalModified {
			foundExternal = true
		}
	}
	if !foundExternal {
		t.Fatalf("expected recovered tab %q with newer disk write to have ExternalModified=true: %+v", oldPath, state.Tabs)
	}
}
