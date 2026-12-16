package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/crueber/downright/assets/brand"
	"github.com/crueber/downright/frontend"
	"github.com/crueber/downright/internal/ops"
)

// LaunchOptions configures GUI startup behavior.
type LaunchOptions struct {
	Files        []string
	StdinTitle   string
	StdinContent string
	HasStdin     bool
}

// RunGUI starts the Wails v3 desktop application over svc.
func RunGUI(svc *ops.Service, opts LaunchOptions) error {
	for _, p := range opts.Files {
		if strings.TrimSpace(p) != "" {
			_, _ = svc.OpenFile(p)
		}
	}
	if opts.HasStdin {
		title := opts.StdinTitle
		if title == "" {
			title = "stdin.md"
		}
		_, _ = svc.OpenStdin(title, opts.StdinContent)
	}

	appSvc := NewAppService(svc)
	var winSeq atomic.Int64

	var app *application.App
	openNewWindow := func() {
		if app == nil {
			return
		}
		n := winSeq.Add(1)
		win := app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name:             fmt.Sprintf("downright-win-%d", n),
			Title:            "Downright",
			Width:            1240,
			Height:           820,
			MinWidth:         480,
			MinHeight:        480,
			BackgroundColour: application.NewRGB(250, 248, 244),
		})
		win.Show()
	}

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
			Middleware: SecurityMiddleware(svc, func() bool {
				return svc.GetConfig().RemoteImages
			}),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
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
					if view, err := svc.OpenFile(resolved); err == nil && view.Document != nil {
						app.Event.Emit("downright:open-file", appSvc.toTab(view.Document, view.Render))
					}
				}
			},
		},
		OnShutdown: func() {
			_ = svc.Close()
		},
	})

	appSvc.bindApp(app, openNewWindow)
	svc.SetOnQuit(app.Quit)
	app.Menu.Set(buildApplicationMenu(app, openNewWindow))

	// Handle macOS / OS Finder file-open events
	app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(ev *application.ApplicationEvent) {
		if ev == nil {
			return
		}
		filePath := ev.Context().Filename()
		if filePath == "" {
			return
		}
		if view, err := svc.OpenFile(filePath); err == nil && view.Document != nil {
			app.Event.Emit("downright:open-file", appSvc.toTab(view.Document, view.Render))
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

func buildApplicationMenu(app *application.App, openNewWindow func()) *application.Menu {
	menu := application.NewMenu()

	appMenu := menu.AddSubmenu("Downright")
	appMenu.AddRole(application.About)
	appMenu.AddSeparator()
	appMenu.Add("Settings...").SetAccelerator("CmdOrCtrl+,").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "settings")
	})
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)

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
	viewMenu.Add("Toggle Outline").SetAccelerator("CmdOrCtrl+\\").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "toggle-toc")
	})
	viewMenu.Add("Toggle Fluid / Static Width").SetAccelerator("Alt+W").OnClick(func(_ *application.Context) {
		app.Event.Emit("downright:menu-action", "toggle-width")
	})
	viewMenu.AddSeparator()
	viewMenu.AddRole(application.ToggleFullscreen)

	windowMenu := menu.AddSubmenu("Window")
	windowMenu.AddRole(application.Minimise)
	windowMenu.AddRole(application.Zoom)

	return menu
}
