package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/theme"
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

func TestPlatformLifecycleOptionsTerminateOnLastWindowClosed(t *testing.T) {
	macOpts, linuxOpts, winOpts := platformLifecycleOptions()
	if !macOpts.ApplicationShouldTerminateAfterLastWindowClosed {
		t.Fatal("expected macOS ApplicationShouldTerminateAfterLastWindowClosed to be true")
	}
	if linuxOpts.DisableQuitOnLastWindowClosed {
		t.Fatal("expected Linux DisableQuitOnLastWindowClosed to be false")
	}
	if winOpts.DisableQuitOnLastWindowClosed {
		t.Fatal("expected Windows DisableQuitOnLastWindowClosed to be false")
	}
}

func TestCloseCoordinatorLastWindowSetsAllowQuit(t *testing.T) {
	guard := &closeCoordinator{}
	guard.registerWindow("win-1")
	guard.registerWindow("win-2")

	// Closing a secondary window must leave app quit guard active while dirty docs remain.
	allow, term := guard.handleWindowClosing("win-2", 2, true)
	if !allow || term {
		t.Fatalf("secondary window handleWindowClosing = (allow=%v, term=%v), want (true, false)", allow, term)
	}
	if guard.shouldAllowQuit(true) {
		t.Fatal("expected shouldAllowQuit(true) to remain false after closing secondary window")
	}

	// Closing the last window while dirty must cancel and keep quit disallowed.
	allow, term = guard.handleWindowClosing("win-1", 1, true)
	if allow || term {
		t.Fatalf("dirty last window handleWindowClosing = (allow=%v, term=%v), want (false, false)", allow, term)
	}
	if guard.shouldAllowQuit(true) {
		t.Fatal("expected shouldAllowQuit(true) to remain false when dirty last window close is cancelled")
	}

	// Once approved, closing the last dirty window must allow window close and app termination.
	guard.allowWindow("win-1")
	allow, term = guard.handleWindowClosing("win-1", 1, true)
	if !allow || !term {
		t.Fatalf("approved last window handleWindowClosing = (allow=%v, term=%v), want (true, true)", allow, term)
	}
	if !guard.shouldAllowQuit(true) {
		t.Fatal("expected shouldAllowQuit(true) to be true after approved last window close")
	}

	// Closing a clean last window must also terminate the app cleanly.
	cleanGuard := &closeCoordinator{}
	cleanGuard.registerWindow("win-clean")
	allow, term = cleanGuard.handleWindowClosing("win-clean", 1, false)
	if !allow || !term {
		t.Fatalf("clean last window handleWindowClosing = (allow=%v, term=%v), want (true, true)", allow, term)
	}
	if !cleanGuard.shouldAllowQuit(true) {
		t.Fatal("expected shouldAllowQuit(true) to be true after clean last window close")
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

func TestAppServiceOpenExternalURLMailtoValidation(t *testing.T) {
	appSvc, _, _ := newTestAppService(t)
	for _, good := range []string{
		"mailto:user@example.com?subject=Hi",
		"mailto:user@example.com?subject=Hi&body=line1%0d%0aline2",
		"mailto:?subject=Feedback&body=Hello%0AWorld",
	} {
		if err := appSvc.OpenExternalURL(good); err != nil {
			t.Fatalf("valid mailto URL %q rejected: %v", good, err)
		}
	}
	for _, bad := range []string{
		"mailto:",
		"mailto:user@example.com\r\nBcc:evil@example.com",
		"mailto:user@example.com?subject=hi%0d%0aBcc:evil@example.com",
		"mailto:user@example.com?attach=/etc/passwd",
		"javascript:alert(1)",
	} {
		if err := appSvc.OpenExternalURL(bad); err == nil {
			t.Fatalf("OpenExternalURL(%q) expected error", bad)
		}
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

func TestRefreshRecentMenuRunsOnMainThread(t *testing.T) {
	mainMenu := application.NewMenu()
	recentMenu := mainMenu.AddSubmenu("Open Recent")

	dispatched := 0
	refreshRecentMenu(recentMenu, mainMenu, []config.RecentFile{
		{Path: "/work/notes.md", Title: "notes.md"},
	}, nil, nil, func(fn func()) {
		dispatched++
		fn()
	})

	if dispatched != 1 {
		t.Fatalf("dispatch calls = %d, want 1", dispatched)
	}
	if item := recentMenu.ItemAt(0); item == nil {
		t.Fatal("expected recent menu item to be populated inside dispatch")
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

func TestAppServiceRenderDocumentSinglePassIncrementalAndForceFull(t *testing.T) {
	appSvc, svc, _ := newTestAppService(t)
	view, err := svc.OpenStdin("render.md", "# Title\n\nFirst paragraph.\n")
	if err != nil {
		t.Fatal(err)
	}
	docID := view.Document.ID

	inc, err := appSvc.RenderDocument(docID, "# Title\n\nSecond paragraph.\n", config.Default(), false)
	if err != nil {
		t.Fatalf("incremental RenderDocument failed: %v", err)
	}
	if !inc.Incremental || inc.FullReplace || len(inc.Patches) == 0 || inc.HTML != "" {
		t.Fatalf("unexpected incremental result: %+v", inc)
	}

	full, err := appSvc.RenderDocument(docID, "# Title\n\nThird paragraph.\n", config.Default(), true)
	if err != nil {
		t.Fatalf("force-full RenderDocument failed: %v", err)
	}
	if !full.FullReplace || full.Incremental || !strings.Contains(full.HTML, "Third paragraph") || len(full.Blocks) == 0 {
		t.Fatalf("unexpected force-full result: fullReplace=%v incremental=%v blocks=%d", full.FullReplace, full.Incremental, len(full.Blocks))
	}
	doc, ok := svc.GetDocument(docID)
	if !ok || !strings.Contains(doc.Content, "Third paragraph") {
		t.Fatalf("document content not updated: %+v", doc)
	}

	if _, err := appSvc.RenderDocument("missing-doc", "# Missing\n", config.Default(), false); err == nil {
		t.Fatal("expected RenderDocument on missing document to return an error")
	}
}

func TestAppServiceRenderDocumentUsesServerConfig(t *testing.T) {
	appSvc, svc, _ := newTestAppService(t)
	src := "---\ntitle: Config Test\n---\n\n# Heading\n"
	view, err := svc.OpenStdin("frontmatter.md", src)
	if err != nil {
		t.Fatal(err)
	}
	docID := view.Document.ID

	first, err := appSvc.RenderDocument(docID, src, config.Default(), true)
	if err != nil {
		t.Fatalf("RenderDocument failed: %v", err)
	}
	if !strings.Contains(first.HTML, "dr-frontmatter") {
		t.Fatalf("expected frontmatter block with default server config")
	}
	if _, err := appSvc.UpdateConfig(json.RawMessage(`{"frontmatter":false}`)); err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	second, err := appSvc.RenderDocument(docID, src, config.Default(), true)
	if err != nil {
		t.Fatalf("RenderDocument after config update failed: %v", err)
	}
	if strings.Contains(second.HTML, "dr-frontmatter") {
		t.Fatalf("expected server config frontmatter=false to disable frontmatter block")
	}
}

func TestAppServiceExportHTMLOverrideDoesNotPersistConfig(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)
	mdPath := filepath.Join(root, "themed.md")
	src := "# Themed\n\nBody.\n"
	if err := os.WriteFile(mdPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	view, err := svc.OpenFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	override := svc.GetConfig()
	override.Theme = "charcoal"
	out, err := appSvc.ExportHTML(view.Document.ID, src, override)
	if err != nil {
		t.Fatalf("ExportHTML failed: %v", err)
	}
	if !strings.Contains(out, "#18181B") {
		t.Fatalf("expected override theme tokens in exported HTML")
	}
	if got := svc.GetConfig().Theme; got != "alabaster" {
		t.Fatalf("ExportHTML persisted theme %q, want alabaster", got)
	}
}

func TestAppServiceGetInitialStateDefaultRecentMarkdown(t *testing.T) {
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

	// 1. Fresh service with empty history opens Welcome.md
	app0, _ := newSession()
	state0 := app0.GetInitialState()
	if len(state0.Tabs) != 1 || state0.Tabs[0].Title != "Welcome.md" || state0.ActiveTab != state0.Tabs[0].ID {
		t.Fatalf("fresh GetInitialState tabs = %+v (active=%q), want Welcome.md", state0.Tabs, state0.ActiveTab)
	}

	// Seed recent history with alpha.md then notes.txt
	alphaPath := filepath.Join(root, "alpha.md")
	txtPath := filepath.Join(root, "notes.txt")
	explicitPath := filepath.Join(root, "explicit.md")
	if err := os.WriteFile(alphaPath, []byte("# Alpha Doc\n\nRemembered by default.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("plain notes\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(explicitPath, []byte("# Explicit Doc\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, seedSvc := newSession()
	if _, err := seedSvc.OpenFile(alphaPath); err != nil {
		t.Fatal(err)
	}
	if _, err := seedSvc.OpenFile(txtPath); err != nil {
		t.Fatal(err)
	}

	// 2. Restart with no designated doc -> reopens alpha.md (skipping notes.txt and Welcome.md)
	app1, _ := newSession()
	state1 := app1.GetInitialState()
	if len(state1.Tabs) != 1 || state1.Tabs[0].Path != alphaPath || state1.ActiveTab != state1.Tabs[0].ID ||
		state1.Tabs[0].LastRender == nil || state1.Tabs[0].LastRender.HTML == "" {
		t.Fatalf("expected alpha.md to open by default, got tabs=%+v active=%q", state1.Tabs, state1.ActiveTab)
	}

	// 3. Explicit doc opened before GetInitialState -> returns only explicit.md, not alpha.md
	app2, svc2 := newSession()
	if _, err := svc2.OpenFile(explicitPath); err != nil {
		t.Fatal(err)
	}
	state2 := app2.GetInitialState()
	if len(state2.Tabs) != 1 || state2.Tabs[0].Path != explicitPath {
		t.Fatalf("expected only explicit.md when designated, got %+v", state2.Tabs)
	}

	// Re-seed recent list back to alpha.md -> notes.txt so explicit.md isn't top recent for checks 4 & 5
	_, reseedSvc := newSession()
	if _, err := reseedSvc.OpenFile(alphaPath); err != nil {
		t.Fatal(err)
	}
	if _, err := reseedSvc.OpenFile(txtPath); err != nil {
		t.Fatal(err)
	}

	// 4. SetSkipDefaultRecent(true) suppresses auto-reopen and falls back to Welcome.md
	app3, _ := newSession()
	app3.SetSkipDefaultRecent(true)
	state3 := app3.GetInitialState()
	if len(state3.Tabs) != 1 || state3.Tabs[0].Title != "Welcome.md" {
		t.Fatalf("SetSkipDefaultRecent(true) expected Welcome.md, got %+v", state3.Tabs)
	}

	// 5. Recent markdown deleted -> skips missing alpha.md and opens remaining valid markdown (explicit.md),
	// then deleting all remaining recent markdown files falls back cleanly to Welcome.md without mutating recent history.
	if err := os.Remove(alphaPath); err != nil {
		t.Fatal(err)
	}
	app4, _ := newSession()
	state4 := app4.GetInitialState()
	if len(state4.Tabs) != 1 || state4.Tabs[0].Path != explicitPath {
		t.Fatalf("expected fallback to remaining recent markdown explicit.md, got %+v", state4.Tabs)
	}

	if err := os.Remove(explicitPath); err != nil {
		t.Fatal(err)
	}
	app5, svc5 := newSession()
	state5 := app5.GetInitialState()
	if len(state5.Tabs) != 1 || state5.Tabs[0].Title != "Welcome.md" {
		t.Fatalf("all recent markdown missing expected Welcome.md fallback, got %+v", state5.Tabs)
	}
	if gotRecent := svc5.RecentFiles(); len(gotRecent) != 3 {
		t.Fatalf("expected RecentFiles preserved (len 3), got %+v", gotRecent)
	}
}

func TestWindowThemeOptions(t *testing.T) {
	bg, macApp, winTheme := windowThemeOptions(theme.Theme{
		ID:     "charcoal",
		Dark:   true,
		Tokens: map[string]string{"--dr-bg": "#18181B"},
	})
	if bg != (application.RGBA{Red: 24, Green: 24, Blue: 27, Alpha: 255}) ||
		macApp != application.NSAppearanceNameDarkAqua ||
		winTheme != application.Dark {
		t.Fatalf("charcoal window options = (%+v, %q, %v)", bg, macApp, winTheme)
	}

	bgSepia, macSepia, winSepia := windowThemeOptions(theme.Theme{
		ID:     "sepia",
		Dark:   false,
		Tokens: map[string]string{"--dr-bg": "#F4ECD8"},
	})
	if bgSepia != (application.RGBA{Red: 244, Green: 236, Blue: 216, Alpha: 255}) ||
		macSepia != application.NSAppearanceNameAqua ||
		winSepia != application.Light {
		t.Fatalf("sepia window options = (%+v, %q, %v)", bgSepia, macSepia, winSepia)
	}

	bgCustom, macCustom, winCustom := windowThemeOptions(theme.Theme{
		ID:     "midnight",
		Dark:   true,
		Tokens: map[string]string{"--dr-bg": "#102030"},
	})
	if bgCustom != (application.RGBA{Red: 16, Green: 32, Blue: 48, Alpha: 255}) ||
		macCustom != application.NSAppearanceNameDarkAqua ||
		winCustom != application.Dark {
		t.Fatalf("custom dark window options = (%+v, %q, %v)", bgCustom, macCustom, winCustom)
	}

	bgFallback, macFallback, winFallback := windowThemeOptions(theme.Theme{
		ID:   "broken-dark",
		Dark: true,
	})
	if bgFallback != (application.RGBA{Red: 24, Green: 24, Blue: 27, Alpha: 255}) ||
		macFallback != application.NSAppearanceNameDarkAqua ||
		winFallback != application.Dark {
		t.Fatalf("fallback dark window options = (%+v, %q, %v)", bgFallback, macFallback, winFallback)
	}
}

func TestAppServiceFolderOperationsAndMenu(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)
	proj := filepath.Join(root, "docs-proj")
	outside := filepath.Join(root, "outside")
	if err := os.MkdirAll(filepath.Join(proj, "guide"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	readmePath := filepath.Join(proj, "README.md")
	chapPath := filepath.Join(proj, "guide", "chap1.md")
	outsidePath := filepath.Join(outside, "leak.md")
	if err := os.WriteFile(readmePath, []byte("# Docs Root\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(chapPath, []byte("# Chapter 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outsidePath, []byte("# Leak\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree, err := appSvc.OpenFolder(proj)
	if err != nil || tree == nil || tree.RootPath != proj || tree.FileCount != 2 {
		t.Fatalf("OpenFolder failed: tree=%+v err=%v", tree, err)
	}

	tab, err := appSvc.OpenFolderFile(chapPath)
	if err != nil || tab == nil || tab.Path != chapPath {
		t.Fatalf("OpenFolderFile inside root failed: tab=%+v err=%v", tab, err)
	}
	if _, err := appSvc.OpenFolderFile(outsidePath); err == nil {
		t.Fatal("expected OpenFolderFile outside root to fail")
	}

	// Active folder with 1 open document hydrates Folder on GetInitialState.
	stateWithDoc := appSvc.GetInitialState()
	if stateWithDoc.Folder == nil || stateWithDoc.Folder.RootPath != proj || len(stateWithDoc.Tabs) != 1 {
		t.Fatalf("unexpected GetInitialState with folder+doc: folder=%+v tabs=%d", stateWithDoc.Folder, len(stateWithDoc.Tabs))
	}

	// Close document inside empty folder: GetInitialState must keep Tabs empty (no Welcome.md fallback).
	if err := appSvc.CloseDocument(tab.ID); err != nil {
		t.Fatal(err)
	}
	emptyDir := filepath.Join(root, "empty-proj")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := appSvc.OpenFolder(emptyDir); err != nil {
		t.Fatal(err)
	}
	emptyState := appSvc.GetInitialState()
	if emptyState.Folder == nil || emptyState.Folder.RootPath != emptyDir || len(emptyState.Tabs) != 0 {
		t.Fatalf("empty folder should not fall back to Welcome.md: folder=%+v tabs=%+v", emptyState.Folder, emptyState.Tabs)
	}

	// RefreshFolder & CloseFolder
	if err := os.WriteFile(filepath.Join(emptyDir, "fresh.md"), []byte("# Fresh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	refreshed, err := appSvc.RefreshFolder()
	if err != nil || refreshed.FileCount != 1 {
		t.Fatalf("RefreshFolder failed: %+v err=%v", refreshed, err)
	}
	appSvc.CloseFolder()
	if _, ok := svc.ActiveFolder(); ok {
		t.Fatal("expected folder closed after CloseFolder")
	}

	// handleDroppedPaths recognizes directories as folder workspaces
	openedTabs, droppedFolder, rejected, notice := handleDroppedPaths(svc, appSvc, []string{proj})
	if droppedFolder == nil || droppedFolder.RootPath != proj || len(openedTabs) != 0 || len(rejected) != 0 || notice != "" {
		t.Fatalf("handleDroppedPaths directory mismatch: folder=%+v tabs=%+v rej=%+v notice=%q", droppedFolder, openedTabs, rejected, notice)
	}

	// Native menu items registered for Folder operations
	menu := application.NewMenu()
	fileMenu := menu.AddSubmenu("File")
	viewMenu := menu.AddSubmenu("View")
	var actions []string
	emit := func(action string) { actions = append(actions, action) }
	addFileFolderMenuItems(fileMenu, emit)
	addViewFolderMenuItem(viewMenu, emit)
	for _, label := range []string{"Open Folder...", "Close Folder", "Toggle Folder Sidebar"} {
		if menu.FindByLabel(label) == nil {
			t.Fatalf("expected menu item %q to be registered", label)
		}
	}
}
