package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/ops"
)

func newTestAppService(t *testing.T) (*AppService, *ops.Service, string) {
	t.Helper()
	root := t.TempDir()
	if canonical, err := filepath.EvalSymlinks(root); err == nil {
		root = canonical
	}
	svc, err := ops.NewService(ops.ServiceOptions{
		ConfigPath:     filepath.Join(root, "config.toml"),
		ThemesDir:      filepath.Join(root, "themes"),
		RecoveryDir:    filepath.Join(root, "recovery"),
		ExecutablePath: "/Applications/Downright.app/Contents/MacOS/Downright",
		SkipRestart:    true,
	})
	if err != nil {
		t.Fatalf("ops.NewService failed: %v", err)
	}
	t.Cleanup(func() {
		_ = svc.Close()
	})
	return NewAppService(svc), svc, root
}

func TestAppServiceDirtyDocsSaveExistingAndDiscard(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)

	cleanPath := filepath.Join(root, "clean.md")
	editedPath := filepath.Join(root, "edited.md")
	if err := os.WriteFile(cleanPath, []byte("# Clean\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(editedPath, []byte("# Original\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.OpenFile(cleanPath); err != nil {
		t.Fatal(err)
	}
	editedView, err := svc.OpenFile(editedPath)
	if err != nil {
		t.Fatal(err)
	}
	untitledView, err := svc.CreateUntitled()
	if err != nil {
		t.Fatal(err)
	}

	if dirty := appSvc.GetDirtyDocuments(); len(dirty) != 0 {
		t.Fatalf("expected 0 dirty docs initially, got %+v", dirty)
	}

	if _, err := svc.UpdateDocument(editedView.Document.ID, "# Saved via Existing\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateDocument(untitledView.Document.ID, "# Draft Untouched\n"); err != nil {
		t.Fatal(err)
	}

	dirty := appSvc.GetDirtyDocuments()
	if len(dirty) != 2 {
		t.Fatalf("expected 2 dirty docs, got %+v", dirty)
	}
	if dirty[0].ID != editedView.Document.ID || dirty[0].IsUntitled {
		t.Fatalf("unexpected first dirty summary: %+v", dirty[0])
	}
	if dirty[1].ID != untitledView.Document.ID || !dirty[1].IsUntitled {
		t.Fatalf("unexpected second dirty summary: %+v", dirty[1])
	}

	res, err := appSvc.SaveExistingDocument(editedView.Document.ID)
	if err != nil {
		t.Fatalf("SaveExistingDocument failed: %v", err)
	}
	if res == nil || res.Dirty || res.Path != editedPath {
		t.Fatalf("unexpected SaveExistingDocument result: %+v", res)
	}
	disk, err := os.ReadFile(editedPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(disk) != "# Saved via Existing\n" {
		t.Fatalf("disk content = %q, want %q", string(disk), "# Saved via Existing\n")
	}

	// Only untitled doc remains dirty; DiscardDirtyDocuments removes it cleanly.
	if err := appSvc.DiscardDirtyDocuments(); err != nil {
		t.Fatalf("DiscardDirtyDocuments failed: %v", err)
	}
	if dirty := appSvc.GetDirtyDocuments(); len(dirty) != 0 {
		t.Fatalf("expected 0 dirty docs after discard, got %+v", dirty)
	}
}

func TestAppServiceCloseAndQuitCallbacks(t *testing.T) {
	appSvc, _, _ := newTestAppService(t)

	var closedWin, confirmedWin string
	var quitCalled bool
	appSvc.bindApp(nil, lifecycleCallbacks{
		closeWindow: func(windowName string) {
			closedWin = windowName
		},
		confirmCloseWindow: func(windowName string) {
			confirmedWin = windowName
		},
		confirmQuit: func() {
			quitCalled = true
		},
	})

	appSvc.CloseCurrentWindow("downright-win-1")
	appSvc.ConfirmCloseWindow("downright-win-2")
	appSvc.ConfirmQuit()

	if closedWin != "downright-win-1" {
		t.Fatalf("closedWin = %q, want downright-win-1", closedWin)
	}
	if confirmedWin != "downright-win-2" {
		t.Fatalf("confirmedWin = %q, want downright-win-2", confirmedWin)
	}
	if !quitCalled {
		t.Fatal("expected confirmQuit callback to be invoked")
	}
}

func TestCloseCoordinatorGuards(t *testing.T) {
	guard := &closeCoordinator{}
	guard.registerWindow("win-1")

	// Clean last window closes without prompting.
	if !guard.shouldAllowWindowClose("win-1", 1, false) {
		t.Fatal("expected clean window close to be allowed")
	}

	// Dirty last window is blocked, while secondary window closes cleanly.
	guard.registerWindow("win-1")
	if guard.shouldAllowWindowClose("win-1", 1, true) {
		t.Fatal("expected dirty last window close to be blocked")
	}
	if !guard.shouldAllowWindowClose("win-2", 2, true) {
		t.Fatal("expected secondary window close to be allowed when another window remains open")
	}

	// Approving the window lets the next closing event through, then consumes the flag.
	guard.allowWindow("win-1")
	if !guard.shouldAllowWindowClose("win-1", 1, true) {
		t.Fatal("expected approved window close to be allowed")
	}
	if guard.shouldAllowWindowClose("win-1", 1, true) {
		t.Fatal("expected one-shot window approval to be cleared after closing")
	}

	// App quit is blocked while dirty unless allowAppQuit is set.
	if !guard.shouldAllowQuit(false) {
		t.Fatal("expected quit to be allowed when no dirty docs exist")
	}
	if guard.shouldAllowQuit(true) {
		t.Fatal("expected quit to be blocked while dirty docs exist")
	}
	guard.allowAppQuit()
	if !guard.shouldAllowQuit(true) {
		t.Fatal("expected quit to be allowed after allowAppQuit")
	}
	guard.registerWindow("win-1")
	if !guard.shouldAllowWindowClose("win-1", 1, true) {
		t.Fatal("expected window close to be allowed once allowAppQuit is set")
	}
}

func TestAppServiceRecentFilesAndPruning(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)

	docA := filepath.Join(root, "alpha.md")
	docB := filepath.Join(root, "nested", "beta.md")
	if err := os.MkdirAll(filepath.Dir(docB), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docA, []byte("# Alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docB, []byte("# Beta\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.OpenFile(docA); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.OpenFile(docB); err != nil {
		t.Fatal(err)
	}

	initState := appSvc.GetInitialState()
	if len(initState.RecentFiles) != 2 || initState.RecentFiles[0].Path != docB || initState.RecentFiles[1].Path != docA {
		t.Fatalf("unexpected InitialState.RecentFiles: %+v", initState.RecentFiles)
	}

	// Delete alpha on disk; OpenRecentFile should prune it cleanly and return an error.
	if err := os.Remove(docA); err != nil {
		t.Fatal(err)
	}
	if tab, err := appSvc.OpenRecentFile(docA); err == nil || tab != nil {
		t.Fatalf("expected error opening missing recent file, got tab=%+v err=%v", tab, err)
	}
	remaining := appSvc.GetRecentFiles()
	if len(remaining) != 1 || remaining[0].Path != docB {
		t.Fatalf("expected missing recent file to be pruned, remaining=%+v", remaining)
	}

	// Opening existing recent file succeeds and returns TabDocument.
	opened, err := appSvc.OpenRecentFile(docB)
	if err != nil || opened == nil || opened.Path != docB {
		t.Fatalf("OpenRecentFile(docB) failed: tab=%+v err=%v", opened, err)
	}

	if afterRemove, err := appSvc.RemoveRecentFile(docB); err != nil || len(afterRemove) != 0 {
		t.Fatalf("RemoveRecentFile failed: remaining=%+v err=%v", afterRemove, err)
	}
	if err := appSvc.ClearRecentFiles(); err != nil {
		t.Fatalf("ClearRecentFiles failed: %v", err)
	}
}

func TestFormatRecentMenuLabelsDisambiguatesDuplicates(t *testing.T) {
	files := []config.RecentFile{
		{Path: "/work/app-a/README.md", Title: "README.md"},
		{Path: "/work/app-b/README.md", Title: "README.md"},
		{Path: "/work/notes.md", Title: "notes.md"},
	}
	got := formatRecentMenuLabels(files)
	want := []string{"README.md — app-a", "README.md — app-b", "notes.md"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("label[%d] = %q, want %q (all=%+v)", i, got[i], want[i], got)
		}
	}
}

func TestHandleDroppedFilesAndMessages(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)

	mdPath := filepath.Join(root, "guide.md")
	txtPath := filepath.Join(root, "notes.txt")
	pngPath := filepath.Join(root, "photo.png")
	pdfPath := filepath.Join(root, "manual.pdf")
	if err := os.WriteFile(mdPath, []byte("# Guide\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("# Not a heading\nplain text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pngPath, []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.7"), 0o644); err != nil {
		t.Fatal(err)
	}

	opened, rejected, notice := handleDroppedFiles(svc, appSvc, []string{mdPath, txtPath, pngPath})
	if len(opened) != 2 {
		t.Fatalf("opened len = %d, want 2: %+v", len(opened), opened)
	}
	if opened[0].Kind != doc.KindMarkdown || opened[0].LastRender.HTML == "" {
		t.Fatalf("first dropped tab should be markdown with HTML: %+v", opened[0])
	}
	if opened[1].Kind != doc.KindPlainText || opened[1].LastRender.HTML != "" {
		t.Fatalf("second dropped tab should be plaintext with empty HTML: %+v", opened[1])
	}
	if len(rejected) != 1 || rejected[0] != "photo.png" {
		t.Fatalf("rejected = %+v, want [photo.png]", rejected)
	}
	if notice != "Downright only opens Markdown (.md) and plain text (.txt) files — “photo.png” cannot be opened." {
		t.Fatalf("unexpected single reject notice: %q", notice)
	}

	multiNotice := FormatUnsupportedDropMessage([]string{"photo.png", "manual.pdf"})
	if multiNotice != "Downright only opens Markdown (.md) and plain text (.txt) files — skipped 2 unsupported files (photo.png, manual.pdf)." {
		t.Fatalf("unexpected multi reject notice: %q", multiNotice)
	}
}

func TestApplicationMenuAndTabKeyBindings(t *testing.T) {
	menu := application.NewMenu()
	windowMenu := menu.AddSubmenu("Window")
	var menuEmitted []string
	addWindowNavigationMenuItems(windowMenu, func(action string) {
		menuEmitted = append(menuEmitted, action)
	})

	for _, label := range []string{"Show Previous Tab", "Show Next Tab", "All Open Tabs..."} {
		if item := menu.FindByLabel(label); item == nil {
			t.Fatalf("expected Window menu item %q to be registered", label)
		}
	}

	var emitted []string
	bindings := buildTabKeyBindings(func(action string) {
		emitted = append(emitted, action)
	})
	nextFn, ok := bindings["Ctrl+Tab"]
	if !ok || nextFn == nil {
		t.Fatal("expected Ctrl+Tab key binding")
	}
	prevFn, ok := bindings["Ctrl+Shift+Tab"]
	if !ok || prevFn == nil {
		t.Fatal("expected Ctrl+Shift+Tab key binding")
	}
	nextFn(nil)
	prevFn(nil)

	if len(emitted) != 2 || emitted[0] != "next-tab" || emitted[1] != "prev-tab" {
		t.Fatalf("unexpected emitted tab actions: %+v", emitted)
	}
}

func TestViewFocusAndHelpShortcutsMenuItems(t *testing.T) {
	menu := application.NewMenu()
	viewMenu := menu.AddSubmenu("View")
	helpMenu := menu.AddSubmenu("Help")

	var emitted []string
	emit := func(action string) {
		emitted = append(emitted, action)
	}
	addViewFocusMenuItem(viewMenu, emit)
	addHelpMenuItems(helpMenu, emit)

	focusItem := menu.FindByLabel("Focus Mode")
	if focusItem == nil {
		t.Fatal("expected View menu item \"Focus Mode\" to be registered")
	}
	shortcutsItem := menu.FindByLabel("Keyboard Shortcuts")
	if shortcutsItem == nil {
		t.Fatal("expected Help menu item \"Keyboard Shortcuts\" to be registered")
	}
}

func TestDefaultExportHTMLFilename(t *testing.T) {
	cases := []struct {
		path  string
		title string
		want  string
	}{
		{path: "/Users/alice/Rolemaster 2nd - Sea Law.md", title: "Rolemaster 2nd - Sea Law.md", want: "Rolemaster 2nd - Sea Law.html"},
		{path: "/tmp/spec.markdown", title: "spec.markdown", want: "spec.html"},
		{path: "/tmp/notes.v2.md", title: "notes.v2.md", want: "notes.v2.html"},
		{path: "/tmp/Release 1.2", title: "Release 1.2", want: "Release 1.2.html"},
		{path: "/tmp/README", title: "README", want: "README.html"},
		{path: "", title: "Draft Notes.md", want: "Draft Notes.html"},
		{path: "", title: "Topic/Subtopic", want: "Topic-Subtopic.html"},
		{path: "", title: "", want: "document.html"},
	}
	for _, tc := range cases {
		if got := defaultExportHTMLFilename(tc.path, tc.title); got != tc.want {
			t.Fatalf("defaultExportHTMLFilename(%q, %q) = %q, want %q", tc.path, tc.title, got, tc.want)
		}
	}
}

func TestAppServiceExportHTMLDoesNotDirtyCleanDocument(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)
	mdPath := filepath.Join(root, "Rolemaster 2nd - Sea Law.md")
	src := "# Sea Law\n\nNaval charts and tides.\n"
	if err := os.WriteFile(mdPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	view, err := svc.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}

	out, err := appSvc.ExportHTML(view.Document.ID, src, config.Default())
	if err != nil {
		t.Fatalf("ExportHTML failed: %v", err)
	}
	if !strings.Contains(out, "<title>Rolemaster 2nd - Sea Law.md</title>") {
		t.Fatalf("expected document title in exported HTML, got: %.200s", out)
	}
	if dirty := appSvc.GetDirtyDocuments(); len(dirty) != 0 {
		t.Fatalf("ExportHTML dirtied a clean document: %+v", dirty)
	}

	// Exporting unsaved live edits keeps the document's title too
	outUnsaved, err := appSvc.ExportHTML(view.Document.ID, "# Updated Draft\n", config.Default())
	if err != nil {
		t.Fatalf("ExportHTML (unsaved content) failed: %v", err)
	}
	if !strings.Contains(outUnsaved, "<title>Rolemaster 2nd - Sea Law.md</title>") || !strings.Contains(outUnsaved, "Updated Draft") {
		t.Fatalf("expected updated draft HTML with preserved title, got: %.240s", outUnsaved)
	}
	if dirty := appSvc.GetDirtyDocuments(); len(dirty) != 0 {
		t.Fatalf("ExportHTML mutated dirty state unexpectedly: %+v", dirty)
	}
}
