package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/crueber/downright/assets/brand"
	"github.com/crueber/downright/frontend"
	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/theme"
)

// LaunchOptions configures GUI startup behavior.
type LaunchOptions struct {
	Files        []string
	StdinTitle   string
	StdinContent string
	HasStdin     bool
}

type closeCoordinator struct {
	allowQuit        atomic.Bool
	windowAllowClose sync.Map // windowName string -> *atomic.Bool
}

func (c *closeCoordinator) registerWindow(name string) {
	if name == "" {
		return
	}
	c.windowAllowClose.Store(name, &atomic.Bool{})
}

func (c *closeCoordinator) allowWindow(name string) {
	if name == "" {
		return
	}
	if v, ok := c.windowAllowClose.Load(name); ok {
		v.(*atomic.Bool).Store(true)
		return
	}
	flag := &atomic.Bool{}
	flag.Store(true)
	c.windowAllowClose.Store(name, flag)
}

func (c *closeCoordinator) shouldAllowWindowClose(name string, windowCount int, hasDirty bool) bool {
	if c.allowQuit.Load() {
		c.windowAllowClose.Delete(name)
		return true
	}
	if v, ok := c.windowAllowClose.Load(name); ok && v.(*atomic.Bool).Load() {
		c.windowAllowClose.Delete(name)
		return true
	}
	if windowCount > 1 || !hasDirty {
		c.windowAllowClose.Delete(name)
		return true
	}
	return false
}

func (c *closeCoordinator) handleWindowClosing(name string, windowCount int, hasDirty bool) (allow bool, terminateApp bool) {
	if !c.shouldAllowWindowClose(name, windowCount, hasDirty) {
		return false, false
	}
	if windowCount <= 1 {
		c.allowAppQuit()
		return true, true
	}
	return true, false
}

func (c *closeCoordinator) allowAppQuit() {
	c.allowQuit.Store(true)
}

func (c *closeCoordinator) shouldAllowQuit(hasDirty bool) bool {
	return c.allowQuit.Load() || !hasDirty
}

func openStartupTargets(svc *ops.Service, opts LaunchOptions) (bool, string) {
	handled, _, notice := openStartupTargetsDetail(svc, opts)
	return handled, notice
}

func openStartupTargetsDetail(svc *ops.Service, opts LaunchOptions) (handled bool, preferredTabID string, notice string) {
	var rejected []string
	var failures []string

	for _, p := range opts.Files {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if info, err := os.Stat(trimmed); err == nil && info.IsDir() {
			tree, err := svc.OpenFolder(trimmed)
			if err != nil {
				failures = append(failures, fmt.Sprintf("%s: %v", filepath.Base(trimmed), err))
				continue
			}
			handled = true
			if firstFile := ops.PickInitialFolderFile(tree); firstFile != "" {
				view, err := svc.OpenFolderFile(firstFile)
				if err != nil {
					failures = append(failures, fmt.Sprintf("%s: %v", filepath.Base(firstFile), err))
				} else if view.Document != nil && preferredTabID == "" {
					preferredTabID = view.Document.ID
				}
			}
			continue
		}
		view, err := svc.OpenFile(trimmed)
		if err != nil {
			if errors.Is(err, doc.ErrUnsupportedFileType) {
				rejected = append(rejected, filepath.Base(trimmed))
			} else {
				failures = append(failures, fmt.Sprintf("%s: %v", filepath.Base(trimmed), err))
			}
			continue
		}
		handled = true
		if view.Document != nil && preferredTabID == "" {
			preferredTabID = view.Document.ID
		}
	}

	if opts.HasStdin {
		title := opts.StdinTitle
		if title == "" {
			title = "stdin.md"
		}
		view, err := svc.OpenStdin(title, opts.StdinContent)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", title, err))
		} else {
			handled = true
			if view.Document != nil && preferredTabID == "" {
				preferredTabID = view.Document.ID
			}
		}
	}

	var notices []string
	if len(rejected) > 0 {
		notices = append(notices, FormatUnsupportedDropMessage(rejected))
	}
	for _, failure := range failures {
		notices = append(notices, "Unable to open "+failure)
	}
	return handled, preferredTabID, strings.Join(notices, " ")
}

// RunGUI starts the Wails v3 desktop application over svc.
func RunGUI(svc *ops.Service, opts LaunchOptions) error {
	hasDesignatedDoc, preferredTabID, startupNotice := openStartupTargetsDetail(svc, opts)
	appSvc := NewAppService(svc)
	appSvc.SetSkipDefaultRecent(hasDesignatedDoc)
	appSvc.SetPreferredActiveTab(preferredTabID)
	appSvc.SetStartupNotice(startupNotice)
	var winSeq atomic.Int64
	guard := &closeCoordinator{}

	var app *application.App
	resolveTargetWindow := func(windowName string, preferred application.Window) application.Window {
		if preferred != nil {
			return preferred
		}
		if app == nil {
			return nil
		}
		if windowName != "" {
			if w, ok := app.Window.GetByName(windowName); ok && w != nil {
				return w
			}
		}
		if w := app.Window.Current(); w != nil {
			return w
		}
		if all := app.Window.GetAll(); len(all) > 0 {
			return all[0]
		}
		return nil
	}

	promptCloseInWindow := func(scope string, preferred application.Window) {
		target := resolveTargetWindow("", preferred)
		if target == nil {
			return
		}
		req := CloseConfirmRequest{
			Scope:      scope,
			WindowName: target.Name(),
			DirtyDocs:  BuildDirtySummaries(svc),
		}
		// Never block AppKit/GTK/Win32 closing or termination hooks waiting on WebView round-trips.
		go func() {
			target.Show()
			target.Focus()
			app.Event.Emit("downright:confirm-close", req)
		}()
	}

	openNewWindow := func() {
		if app == nil {
			return
		}
		n := winSeq.Add(1)
		winName := fmt.Sprintf("downright-win-%d", n)
		guard.registerWindow(winName)
		bg, macAppearance, winTheme := windowThemeOptions(svc.ActiveTheme())
		win := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:             winName,
			Title:            "Downright",
			Width:            1240,
			Height:           820,
			MinWidth:         480,
			MinHeight:        480,
			BackgroundColour: bg,
			Mac: application.MacWindow{
				Appearance: macAppearance,
			},
			Windows: application.WindowsWindow{
				Theme: winTheme,
			},
			EnableFileDrop: true,
		})
		win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
			windowCount := len(app.Window.GetAll())
			allow, _ := guard.handleWindowClosing(winName, windowCount, svc.HasDirtyDocuments())
			if allow {
				return
			}
			e.Cancel()
			promptCloseInWindow("window", win)
		})
		win.OnWindowEvent(events.Common.WindowFilesDropped, func(ev *application.WindowEvent) {
			if ev == nil {
				return
			}
			dropped := ev.Context().DroppedFiles()
			if len(dropped) == 0 {
				return
			}
			opened, openedFolder, rejected, notice := handleDroppedPaths(svc, appSvc, dropped)
			win.Show()
			win.Focus()
			if openedFolder != nil {
				app.Event.Emit("downright:open-folder", openedFolder)
			}
			for _, tab := range opened {
				app.Event.Emit("downright:open-file", tab)
			}
			if notice != "" {
				app.Event.Emit("downright:drop-notice", DropNoticePayload{
					WindowName: winName,
					Message:    notice,
					Rejected:   rejected,
				})
			}
		})
	}

	macOpts, linuxOpts, winOpts := platformLifecycleOptions()
	app = application.New(application.Options{
		Name:             "Downright",
		Description:      "Snappy offline Markdown viewer and editor",
		Icon:             brand.IconPNG,
		FileAssociations: []string{".md", ".markdown", ".mdown", ".mkd"},
		Services: []application.Service{
			application.NewService(appSvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontend.Dist),
			Middleware: SecurityMiddlewareWithTheme(
				svc,
				func() bool {
					return svc.GetConfig().RemoteImages
				},
				func() (theme.Theme, config.Config) {
					return svc.ActiveTheme(), svc.GetConfig()
				},
			),
		},
		Mac:     macOpts,
		Linux:   linuxOpts,
		Windows: winOpts,
		ShouldQuit: func() bool {
			if guard.shouldAllowQuit(svc.HasDirtyDocuments()) {
				return true
			}
			if len(app.Window.GetAll()) == 0 {
				_ = svc.FlushAllSwaps()
				return true
			}
			promptCloseInWindow("app", nil)
			return false
		},
		KeyBindings: buildTabKeyBindings(func(action string) {
			if app != nil {
				app.Event.Emit("downright:menu-action", action)
			}
		}),
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "us.crueber.downright",
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if app == nil {
					return
				}
				if w := app.Window.Current(); w != nil {
					w.Show()
					w.Focus()
				} else {
					openNewWindow()
				}
				for _, arg := range data.Args {
					if arg == "" || strings.HasPrefix(arg, "-") {
						continue
					}
					resolved := arg
					if !filepath.IsAbs(resolved) && data.WorkingDir != "" {
						resolved = filepath.Join(data.WorkingDir, resolved)
					}
					if info, statErr := os.Stat(resolved); statErr == nil && info.IsDir() {
						if tree, err := svc.OpenFolder(resolved); err == nil {
							app.Event.Emit("downright:open-folder", &tree)
							continue
						}
					}
					if view, err := svc.OpenFile(resolved); err == nil && view.Document != nil {
						app.Event.Emit("downright:open-file", appSvc.toTab(view.Document, view.Render))
					} else if errors.Is(err, doc.ErrUnsupportedFileType) {
						targetWin := ""
						if cur := app.Window.Current(); cur != nil {
							targetWin = cur.Name()
						}
						base := filepath.Base(resolved)
						app.Event.Emit("downright:drop-notice", DropNoticePayload{
							WindowName: targetWin,
							Message:    FormatUnsupportedDropMessage([]string{base}),
							Rejected:   []string{base},
						})
					}
				}
			},
		},
		OnShutdown: func() {
			_ = svc.Close()
		},
	})

	appSvc.bindApp(app, lifecycleCallbacks{
		openWindow: openNewWindow,
		closeWindow: func(windowName string) {
			if target := resolveTargetWindow(windowName, nil); target != nil {
				go target.Close()
			}
		},
		confirmCloseWindow: func(windowName string) {
			if target := resolveTargetWindow(windowName, nil); target != nil {
				guard.allowWindow(target.Name())
				go target.Close()
			}
		},
		confirmQuit: func() {
			guard.allowAppQuit()
			go app.Quit()
		},
	})
	svc.SetOnQuit(func() {
		guard.allowAppQuit()
		app.Quit()
	})
	openRecentFromMenu := func(filePath string) {
		view, err := svc.OpenFile(filePath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				_, _ = svc.RemoveRecentFile(filePath)
			}
			return
		}
		if view.Document == nil {
			return
		}
		if w := resolveTargetWindow("", nil); w != nil {
			w.Show()
			w.Focus()
		} else {
			openNewWindow()
		}
		app.Event.Emit("downright:open-file", appSvc.toTab(view.Document, view.Render))
	}
	clearRecentFromMenu := func() {
		_ = svc.ClearRecentFiles()
	}

	mainMenu, recentMenu := buildApplicationMenu(app, openNewWindow)
	populateRecentMenu(recentMenu, svc.RecentFiles(), openRecentFromMenu, clearRecentFromMenu)
	app.Menu.Set(mainMenu)

	svc.SetOnRecentChanged(func(files []config.RecentFile) {
		refreshRecentMenu(recentMenu, mainMenu, files, openRecentFromMenu, clearRecentFromMenu, application.InvokeSync)
		app.Event.Emit("downright:recent-files", files)
	})

	// Handle macOS / OS Finder file-open events
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(ev *application.ApplicationEvent) {
		if ev == nil {
			return
		}
		filePath := ev.Context().Filename()
		if filePath == "" {
			return
		}
		appSvc.SetSkipDefaultRecent(true)
		if info, statErr := os.Stat(filePath); statErr == nil && info.IsDir() {
			if tree, err := svc.OpenFolder(filePath); err == nil {
				if w := resolveTargetWindow("", nil); w != nil {
					w.Show()
					w.Focus()
				} else {
					openNewWindow()
				}
				app.Event.Emit("downright:open-folder", &tree)
			}
			return
		}
		if view, err := svc.OpenFile(filePath); err == nil && view.Document != nil {
			app.Event.Emit("downright:open-file", appSvc.toTab(view.Document, view.Render))
		} else if errors.Is(err, doc.ErrUnsupportedFileType) {
			targetWin := ""
			if w := resolveTargetWindow("", nil); w != nil {
				w.Show()
				w.Focus()
				targetWin = w.Name()
			} else {
				openNewWindow()
			}
			base := filepath.Base(filePath)
			app.Event.Emit("downright:drop-notice", DropNoticePayload{
				WindowName: targetWin,
				Message:    FormatUnsupportedDropMessage([]string{base}),
				Rejected:   []string{base},
			})
		}
	})

	openNewWindow()

	// Async background update check after startup (never blocks cold launch)
	if svc.GetConfig().AutoCheckUpdates {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if info, err := svc.CheckUpdate(ctx); err == nil && info.Available {
				app.Event.Emit("downright:update-available", info)
			}
		}()
	}

	return app.Run()
}

func buildApplicationMenu(app *application.App, openNewWindow func()) (mainMenu *application.Menu, recentMenu *application.Menu) {
	menu := application.NewMenu()

	appMenu := menu.AddSubmenu("Downright")
	appMenu.AddRole(application.About)
	appMenu.AddSeparator()
	appMenu.Add("Settings...").SetAccelerator("CmdOrCtrl+,").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "settings")
	})
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)

	emitMenuAction := func(action string) {
		if app != nil {
			app.Event.Emit("downright:menu-action", action)
		}
	}

	fileMenu := menu.AddSubmenu("File")
	fileMenu.Add("New Tab").SetAccelerator("CmdOrCtrl+N").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "new")
	})
	fileMenu.Add("New Window").SetAccelerator("CmdOrCtrl+Shift+N").OnClick(func(_ *application.Context) {
		openNewWindow()
	})
	fileMenu.Add("Open...").SetAccelerator("CmdOrCtrl+O").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "open")
	})
	addFileFolderMenuItems(fileMenu, emitMenuAction)
	recentMenu = fileMenu.AddSubmenu("Open Recent")
	fileMenu.AddSeparator()
	fileMenu.Add("Save").SetAccelerator("CmdOrCtrl+S").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "save")
	})
	fileMenu.Add("Save As...").SetAccelerator("CmdOrCtrl+Shift+S").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "save-as")
	})
	fileMenu.Add("Export Standalone HTML...").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "export-html")
	})
	fileMenu.Add("Print...").SetAccelerator("CmdOrCtrl+P").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "print")
	})
	fileMenu.AddSeparator()
	fileMenu.Add("Close Tab").SetAccelerator("CmdOrCtrl+W").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "close-tab")
	})

	editMenu := menu.AddSubmenu("Edit")
	editMenu.AddRole(application.Undo)
	editMenu.AddRole(application.Redo)
	editMenu.AddSeparator()
	editMenu.AddRole(application.Cut)
	editMenu.AddRole(application.Copy)
	editMenu.AddRole(application.Paste)
	editMenu.AddRole(application.SelectAll)
	editMenu.AddSeparator()
	editMenu.Add("Find...").SetAccelerator("CmdOrCtrl+F").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "find")
	})

	viewMenu := menu.AddSubmenu("View")
	viewMenu.Add("Read Mode").SetAccelerator("CmdOrCtrl+1").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "mode-viewer")
	})
	viewMenu.Add("Split Mode").SetAccelerator("CmdOrCtrl+2").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "mode-split")
	})
	viewMenu.Add("Write Mode").SetAccelerator("CmdOrCtrl+3").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "mode-editor")
	})
	viewMenu.AddSeparator()
	addViewFolderMenuItem(viewMenu, emitMenuAction)
	viewMenu.Add("Toggle Outline").SetAccelerator("CmdOrCtrl+\\").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "toggle-toc")
	})
	viewMenu.Add("Toggle Fluid / Static Width").SetAccelerator("Alt+W").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "toggle-width")
	})
	addViewFocusMenuItem(viewMenu, emitMenuAction)
	viewMenu.AddSeparator()
	viewMenu.AddRole(application.ToggleFullscreen)

	windowMenu := menu.AddSubmenu("Window")
	addWindowNavigationMenuItems(windowMenu, emitMenuAction)
	windowMenu.AddSeparator()
	windowMenu.AddRole(application.Minimise)
	windowMenu.AddRole(application.Zoom)

	helpMenu := menu.AddSubmenu("Help")
	addHelpMenuItems(helpMenu, emitMenuAction)

	return menu, recentMenu
}

func addFileFolderMenuItems(fileMenu *application.Menu, emit func(action string)) {
	if fileMenu == nil {
		return
	}
	fileMenu.Add("Open Folder...").SetAccelerator("CmdOrCtrl+Alt+O").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("open-folder")
		}
	})
	fileMenu.Add("Close Folder").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("close-folder")
		}
	})
}

func addViewFolderMenuItem(viewMenu *application.Menu, emit func(action string)) {
	if viewMenu == nil {
		return
	}
	viewMenu.Add("Toggle Folder Sidebar").SetAccelerator("CmdOrCtrl+B").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("toggle-folder")
		}
	})
}

func addViewFocusMenuItem(viewMenu *application.Menu, emit func(action string)) {
	if viewMenu == nil {
		return
	}
	viewMenu.Add("Focus Mode").SetAccelerator("CmdOrCtrl+Shift+F").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("toggle-focus")
		}
	})
}

func addHelpMenuItems(helpMenu *application.Menu, emit func(action string)) {
	if helpMenu == nil {
		return
	}
	helpMenu.Add("Keyboard Shortcuts").SetAccelerator("CmdOrCtrl+/").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("toggle-shortcuts")
		}
	})
}

func addWindowNavigationMenuItems(windowMenu *application.Menu, emit func(action string)) {
	if windowMenu == nil {
		return
	}
	windowMenu.Add("Show Previous Tab").SetAccelerator("CmdOrCtrl+Shift+[").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("prev-tab")
		}
	})
	windowMenu.Add("Show Next Tab").SetAccelerator("CmdOrCtrl+Shift+]").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("next-tab")
		}
	})
	windowMenu.Add("All Open Tabs...").OnClick(func(_ *application.Context) {
		if emit != nil {
			emit("toggle-tabs-menu")
		}
	})
}

func buildTabKeyBindings(emit func(action string)) map[string]func(application.Window) {
	return map[string]func(application.Window){
		"Ctrl+Tab": func(_ application.Window) {
			if emit != nil {
				emit("next-tab")
			}
		},
		"Ctrl+Shift+Tab": func(_ application.Window) {
			if emit != nil {
				emit("prev-tab")
			}
		},
	}
}

func formatRecentMenuLabels(files []config.RecentFile) []string {
	titleCounts := make(map[string]int, len(files))
	titles := make([]string, len(files))
	for i, f := range files {
		title := strings.TrimSpace(f.Title)
		if title == "" {
			title = filepath.Base(f.Path)
		}
		titles[i] = title
		titleCounts[title]++
	}
	labels := make([]string, len(files))
	for i, f := range files {
		title := titles[i]
		if titleCounts[title] > 1 {
			parent := filepath.Base(filepath.Dir(f.Path))
			if parent != "" && parent != "." && parent != string(filepath.Separator) {
				labels[i] = fmt.Sprintf("%s — %s", title, parent)
				continue
			}
		}
		labels[i] = title
	}
	return labels
}

func refreshRecentMenu(recentMenu, mainMenu *application.Menu, files []config.RecentFile, onOpen func(path string), onClear func(), dispatch func(func())) {
	if recentMenu == nil || mainMenu == nil {
		return
	}
	if dispatch == nil {
		dispatch = func(fn func()) { fn() }
	}
	dispatch(func() {
		populateRecentMenu(recentMenu, files, onOpen, onClear)
		mainMenu.Update()
	})
}

func populateRecentMenu(recentMenu *application.Menu, files []config.RecentFile, onOpen func(path string), onClear func()) {
	if recentMenu == nil {
		return
	}
	recentMenu.Clear()
	if len(files) == 0 {
		recentMenu.Add("No Recent Files").SetEnabled(false)
		return
	}
	limit := len(files)
	if limit > config.MaxRecentFiles {
		limit = config.MaxRecentFiles
	}
	labels := formatRecentMenuLabels(files[:limit])
	for i := 0; i < limit; i++ {
		targetPath := files[i].Path
		recentMenu.Add(labels[i]).OnClick(func(_ *application.Context) {
			if onOpen != nil {
				onOpen(targetPath)
			}
		})
	}
	recentMenu.AddSeparator()
	recentMenu.Add("Clear Recent").OnClick(func(_ *application.Context) {
		if onClear != nil {
			onClear()
		}
	})
}

func windowThemeOptions(t theme.Theme) (bg application.RGBA, macAppearance application.MacAppearanceType, winTheme application.Theme) {
	r, g, b, err := theme.ParseHexRGB(t.Tokens["--dr-bg"])
	if err != nil {
		if t.Dark {
			r, g, b = 24, 24, 27
		} else {
			r, g, b = 250, 248, 244
		}
	}
	bg = application.NewRGB(r, g, b)
	if t.Dark {
		macAppearance = application.NSAppearanceNameDarkAqua
		winTheme = application.Dark
	} else {
		macAppearance = application.NSAppearanceNameAqua
		winTheme = application.Light
	}
	return bg, macAppearance, winTheme
}

func platformLifecycleOptions() (application.MacOptions, application.LinuxOptions, application.WindowsOptions) {
	return application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		application.LinuxOptions{
			DisableQuitOnLastWindowClosed: false,
		},
		application.WindowsOptions{
			DisableQuitOnLastWindowClosed: false,
		}
}
