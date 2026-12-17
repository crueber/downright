package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/crueber/downright/internal/config"
	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/markdown"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/ui"
	wailsupdater "github.com/wailsapp/wails/v3/pkg/updater"
)

const (
	exitOK    = 0
	exitErr   = 1
	exitUsage = 2
)

func main() {
	wailsupdater.HandleHelperMode()
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, defaultLaunchGUI))
}

type guiLauncher func(svc *ops.Service, opts ui.LaunchOptions) error

// readStdinLimited reads at most doc.MaxDocumentBytes from stdin so unbounded piped
// input cannot exhaust memory. Oversized input returns a clear error.
func readStdinLimited(stdin io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(stdin, int64(doc.MaxDocumentBytes)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > doc.MaxDocumentBytes {
		return nil, fmt.Errorf("stdin exceeds maximum document size of %d bytes", doc.MaxDocumentBytes)
	}
	return data, nil
}

func defaultLaunchGUI(svc *ops.Service, opts ui.LaunchOptions) error {
	return ui.RunGUI(svc, opts)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, launchGUI guiLauncher) int {
	if len(args) > 0 {
		switch args[0] {
		case "-h", "--help", "help":
			printRootHelp(stdout)
			return exitOK
		case "version":
			return runVersion(args[1:], stdout, stderr)
		case "themes":
			return runThemes(args[1:], stdout, stderr)
		case "assoc":
			return runAssoc(args[1:], stdout, stderr)
		case "update":
			return runUpdate(args[1:], stdout, stderr)
		case "render", "export":
			return runRender(args[1:], stdin, stdout, stderr)
		case "check":
			return runCheck(args[1:], stdin, stdout, stderr)
		case "open":
			return runGUIEntry(args[1:], stdin, stdout, stderr, launchGUI)
		}
	}
	return runGUIEntry(args, stdin, stdout, stderr, launchGUI)
}

var newService = ops.NewService

func runGUIEntry(args []string, stdin io.Reader, stdout, stderr io.Writer, launchGUI guiLauncher) int {
	var files []string
	var hasStdin bool
	var stdinContent string

	for _, a := range args {
		if a == "-h" || a == "--help" {
			printRootHelp(stdout)
			return exitOK
		}
		if a == "-" {
			b, err := readStdinLimited(stdin)
			if err != nil {
				fmt.Fprintf(stderr, "downright: read stdin: %v\n", err)
				return exitErr
			}
			hasStdin = true
			stdinContent = string(b)
			continue
		}
		if strings.HasPrefix(a, "-psn_") {
			continue
		}
		if strings.HasPrefix(a, "-") {
			fmt.Fprintf(stderr, "downright: unknown flag %q\n", a)
			printRootHelp(stderr)
			return exitUsage
		}
		files = append(files, a)
	}

	var extNotify atomic.Pointer[func(string)]
	svc, err := newService(ops.ServiceOptions{
		OnExternalChange: func(docID string) {
			if fn := extNotify.Load(); fn != nil && *fn != nil {
				(*fn)(docID)
			}
		},
	})
	if err != nil {
		fmt.Fprintf(stderr, "downright: init: %v\n", err)
		return exitErr
	}
	defer func() { _ = svc.Close() }()

	if err := launchGUI(svc, ui.LaunchOptions{
		Files:        files,
		StdinTitle:   "stdin.md",
		StdinContent: stdinContent,
		HasStdin:     hasStdin,
	}); err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	return exitOK
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Emit JSON output")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright version [--json]")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}

	ver := ops.VersionString()
	if *asJSON {
		writeJSON(stdout, map[string]string{"version": ver})
		return exitOK
	}
	fmt.Fprintf(stdout, "downright %s\n", ver)
	return exitOK
}

func runThemes(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("themes", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Emit JSON output")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright themes [--json]")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}

	themes, err := ops.ListAvailableThemes("")
	if err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	if *asJSON {
		writeJSON(stdout, themes)
		return exitOK
	}
	for _, t := range themes {
		fmt.Fprintf(stdout, "%-16s %-22s (%s)\n", t.ID, t.Name, t.Source)
	}
	return exitOK
}

func runAssoc(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprintln(stdout, "Usage: downright assoc <status|register> [--json]")
		if len(args) == 0 {
			return exitUsage
		}
		return exitOK
	}

	sub := args[0]
	fs := flag.NewFlagSet("assoc "+sub, flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Emit JSON output")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright assoc <status|register> [--json]")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}

	svc, err := newService(ops.ServiceOptions{DisableRecovery: true, DisableThemeWatch: true})
	if err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	defer func() { _ = svc.Close() }()

	switch sub {
	case "status":
		st := svc.GetAssocStatus()
		if *asJSON {
			writeJSON(stdout, st)
			return exitOK
		}
		fmt.Fprintf(stdout, "platform=%s supported=%v default=%v handler=%q\n%s\n",
			st.Platform, st.Supported, st.IsDefault, st.CurrentHandler, st.Message)
		return exitOK
	case "register":
		res := svc.RegisterFileAssociations()
		if *asJSON {
			writeJSON(stdout, res)
		} else {
			fmt.Fprintf(stdout, "success=%v default=%v\n%s\n", res.Success, res.IsDefault, res.Message)
		}
		if !res.Success {
			return exitErr
		}
		return exitOK
	default:
		fmt.Fprintf(stderr, "downright assoc: unknown subcommand %q\n", sub)
		return exitUsage
	}
}

func runUpdate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(stderr)
	check := fs.Bool("check", false, "Check GitHub Releases for updates")
	asJSON := fs.Bool("json", false, "Emit JSON output")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright update --check [--json]")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}
	if !*check {
		fs.Usage()
		return exitUsage
	}

	svc, err := newService(ops.ServiceOptions{DisableRecovery: true, DisableThemeWatch: true})
	if err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	defer func() { _ = svc.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := svc.CheckUpdate(ctx)
	if *asJSON {
		if err != nil {
			writeJSON(stdout, map[string]any{"error": err.Error(), "currentVersion": svc.Version()})
			return exitErr
		}
		writeJSON(stdout, info)
		if info.Error != "" {
			return exitErr
		}
		return exitOK
	}
	if err != nil {
		fmt.Fprintf(stderr, "downright update: %v\n", err)
		return exitErr
	}
	if info.Error != "" {
		fmt.Fprintf(stderr, "downright update: %s\n", info.Error)
		return exitErr
	}
	fmt.Fprintf(stdout, "current=%s latest=%s available=%v (%s)\n", info.CurrentVersion, info.LatestVersion, info.Available, info.Message)
	return exitOK
}

func reorderFlagsFirst(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
			} else if valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

func runRender(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args = reorderFlagsFirst(args, map[string]bool{"out": true, "theme": true})
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("out", "", "Write standalone HTML to file")
	themeID := fs.String("theme", "", "Theme ID override")
	asJSON := fs.Bool("json", false, "Emit JSON render metadata")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright render <file|-> [--out file.html] [--theme id] [--json]")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return exitUsage
	}

	target := fs.Arg(0)
	svc, err := newService(ops.ServiceOptions{DisableRecovery: true, DisableThemeWatch: true})
	if err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	defer func() { _ = svc.Close() }()

	var exportCfg config.Config
	if *themeID != "" {
		if _, ok := svc.GetTheme(*themeID); !ok {
			fmt.Fprintf(stderr, "downright render: unknown theme %q\n", *themeID)
			return exitErr
		}
		exportCfg = svc.GetConfig()
		exportCfg.Theme = *themeID
	}

	var docID string
	var renderRes markdown.RenderResult
	if target == "-" {
		raw, err := readStdinLimited(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "downright render: read stdin: %v\n", err)
			return exitErr
		}
		view, err := svc.OpenStdin("stdin.md", string(raw))
		if err != nil {
			fmt.Fprintf(stderr, "downright render: %v\n", err)
			return exitErr
		}
		docID = view.Document.ID
		renderRes = view.Render
	} else {
		view, err := svc.OpenFileNoRecent(target)
		if err != nil {
			fmt.Fprintf(stderr, "downright render: %v\n", err)
			return exitErr
		}
		docID = view.Document.ID
		renderRes = view.Render
	}

	var htmlOut string
	var exportErr error
	if *themeID != "" {
		htmlOut, exportErr = svc.ExportHTMLWithConfig(docID, exportCfg)
	} else {
		htmlOut, exportErr = svc.ExportHTML(docID)
	}
	if exportErr != nil {
		fmt.Fprintf(stderr, "downright render: %v\n", exportErr)
		return exitErr
	}

	if *outPath != "" {
		absOut, err := filepath.Abs(*outPath)
		if err != nil {
			fmt.Fprintf(stderr, "downright render: %v\n", err)
			return exitErr
		}
		if err := svc.WriteAtomicFile(absOut, []byte(htmlOut)); err != nil {
			fmt.Fprintf(stderr, "downright render: write %s: %v\n", absOut, err)
			return exitErr
		}
	}

	if *asJSON {
		writeJSON(stdout, map[string]any{
			"docId":   docID,
			"stats":   renderRes.Stats,
			"toc":     renderRes.TOC,
			"parseMs": renderRes.ParseMs,
			"outPath": *outPath,
			"html":    htmlOut,
		})
		return exitOK
	}

	if *outPath == "" {
		_, _ = io.WriteString(stdout, htmlOut)
	}
	return exitOK
}

func runCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	args = reorderFlagsFirst(args, nil)
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Emit JSON check report")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: downright check <file|-> [--json]")
	}
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return exitOK
		}
		return exitUsage
	}
	if fs.NArg() != 1 {
		fs.Usage()
		return exitUsage
	}

	svc, err := newService(ops.ServiceOptions{DisableRecovery: true, DisableThemeWatch: true})
	if err != nil {
		fmt.Fprintf(stderr, "downright: %v\n", err)
		return exitErr
	}
	defer func() { _ = svc.Close() }()

	target := fs.Arg(0)
	var view ops.DocumentView
	if target == "-" {
		raw, err := readStdinLimited(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "downright check: %v\n", err)
			return exitErr
		}
		view, err = svc.OpenStdin("stdin.md", string(raw))
		if err != nil {
			fmt.Fprintf(stderr, "downright check: %v\n", err)
			return exitErr
		}
	} else {
		view, err = svc.OpenFileNoRecent(target)
		if err != nil {
			fmt.Fprintf(stderr, "downright check: %v\n", err)
			return exitErr
		}
	}

	if *asJSON {
		writeJSON(stdout, map[string]any{
			"title":   view.Document.Title,
			"stats":   view.Render.Stats,
			"toc":     view.Render.TOC,
			"parseMs": view.Render.ParseMs,
		})
		return exitOK
	}
	fmt.Fprintf(stdout, "%s: lines=%d words=%d blocks=%d parseMs=%.2f remoteBlocked=%d\n",
		view.Document.Title, view.Render.Stats.Lines, view.Render.Stats.Words,
		view.Render.Stats.Blocks, view.Render.ParseMs, view.Render.Stats.RemoteImagesBlocked)
	return exitOK
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

func printRootHelp(w io.Writer) {
	fmt.Fprint(w, `Downright — snappy offline Markdown viewer and editor

Usage:
  downright [files... | -]              Open Markdown file(s) or stdin in the desktop app
  downright open [files... | -]         Alias to open files in the desktop app
  downright render <file|-> [flags]     Render Markdown to standalone offline HTML
  downright export <file|-> [flags]     Alias for render
  downright check <file|-> [--json]     Parse and report document stats & security posture
  downright themes [--json]             List available built-in and user themes
  downright assoc <status|register>     Inspect or register OS .md file associations
  downright update --check [--json]     Check GitHub Releases for signed updates
  downright version [--json]            Print version information
  downright --help                      Show this help

Exit codes:
  0  Success
  1  Operational failure
  2  Invalid command usage
`)
}
