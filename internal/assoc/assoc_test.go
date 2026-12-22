package assoc

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildDesktopEntry(t *testing.T) {
	entry := BuildDesktopEntry(`/opt/Downright App/downright$bin`)

	if !strings.Contains(entry, "[Desktop Entry]") {
		t.Fatalf("missing [Desktop Entry] header: %q", entry)
	}
	if !strings.Contains(entry, "Icon=downright\n") {
		t.Fatalf("missing Icon=downright line in desktop entry:\n%s", entry)
	}
	if !strings.Contains(entry, `Exec="/opt/Downright App/downright\$bin" %F`) {
		t.Fatalf("unexpected Exec line in desktop entry:\n%s", entry)
	}
	if !strings.Contains(entry, "Keywords=") || !strings.Contains(entry, "markdown;") {
		t.Fatalf("missing Keywords= line in desktop entry:\n%s", entry)
	}
	if !strings.Contains(entry, "StartupWMClass=downright\n") {
		t.Fatalf("missing StartupWMClass=downright line in desktop entry:\n%s", entry)
	}
	if !strings.Contains(entry, "MimeType=text/markdown;text/x-markdown;") {
		t.Fatalf("missing MimeType line in desktop entry:\n%s", entry)
	}
}

func TestMimeAppsParsingAndUpsert(t *testing.T) {
	initial := `# User MIME preferences
[Added Associations]
text/plain=org.gnome.TextEditor.desktop;

[Default Applications]
text/plain=org.gnome.TextEditor.desktop
text/markdown=code.desktop
`
	if got := ParseMimeAppsDefault(initial, "text/markdown"); got != "code.desktop" {
		t.Fatalf("ParseMimeAppsDefault got %q, want code.desktop", got)
	}
	if got := ParseMimeAppsDefault(initial, "text/x-markdown"); got != "" {
		t.Fatalf("ParseMimeAppsDefault unexpected hit %q", got)
	}

	updated := UpsertMimeAppsDefault(initial, DesktopFileName, DesktopMimeTypes)

	if got := ParseMimeAppsDefault(updated, "text/markdown"); got != DesktopFileName {
		t.Fatalf("updated text/markdown = %q, want %q\n%s", got, DesktopFileName, updated)
	}
	if got := ParseMimeAppsDefault(updated, "text/x-markdown"); got != DesktopFileName {
		t.Fatalf("updated text/x-markdown = %q, want %q\n%s", got, DesktopFileName, updated)
	}
	if !strings.Contains(updated, "text/plain=org.gnome.TextEditor.desktop") {
		t.Fatalf("lost unrelated association:\n%s", updated)
	}
	if strings.Count(updated, "text/markdown=") != 1 {
		t.Fatalf("duplicate text/markdown entries:\n%s", updated)
	}
}

func TestUpsertMimeAppsCreatesSection(t *testing.T) {
	initial := "[Added Associations]\ntext/plain=vim.desktop\n"
	updated := UpsertMimeAppsDefault(initial, DesktopFileName, DesktopMimeTypes)

	if !strings.Contains(updated, "[Default Applications]") {
		t.Fatalf("expected [Default Applications] section:\n%s", updated)
	}
	if got := ParseMimeAppsDefault(updated, "text/markdown"); got != DesktopFileName {
		t.Fatalf("text/markdown = %q, want %q", got, DesktopFileName)
	}
	if got := ParseMimeAppsDefault(updated, "text/x-markdown"); got != DesktopFileName {
		t.Fatalf("text/x-markdown = %q, want %q", got, DesktopFileName)
	}
}

func TestGetStatusAndRegisterOutsideBundleSafe(t *testing.T) {
	st := GetStatus()
	if st.Platform != runtime.GOOS {
		t.Fatalf("Platform = %q, want %q", st.Platform, runtime.GOOS)
	}
	if len(st.Extensions) != len(Extensions) {
		t.Fatalf("Extensions len = %d, want %d", len(st.Extensions), len(Extensions))
	}

	if runtime.GOOS == "darwin" {
		// Outside a .app bundle (`go test`), Register must fail gracefully without crashing.
		res := Register()
		if res.Success {
			t.Fatalf("expected Register outside .app bundle to report Success=false, got %+v", res)
		}
		if res.Message == "" {
			t.Fatalf("expected helpful message from Register outside .app bundle")
		}
	}
}

func TestInstallDesktopIcons(t *testing.T) {
	dir := t.TempDir()
	if err := InstallDesktopIcons(dir); err != nil {
		t.Fatalf("InstallDesktopIcons failed: %v", err)
	}

	svgPath := filepath.Join(dir, "icons", "hicolor", "scalable", "apps", "downright.svg")
	svg, err := os.ReadFile(svgPath)
	if err != nil || !bytes.Contains(svg, []byte("<svg")) {
		t.Fatalf("expected valid SVG at %s: err=%v", svgPath, err)
	}

	pngPath := filepath.Join(dir, "icons", "hicolor", "256x256", "apps", "downright.png")
	pngData, err := os.ReadFile(pngPath)
	if err != nil || len(pngData) < 8 || !bytes.HasPrefix(pngData, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("expected valid PNG at %s: err=%v", pngPath, err)
	}

	png512Path := filepath.Join(dir, "icons", "hicolor", "512x512", "apps", "downright.png")
	png512Data, err := os.ReadFile(png512Path)
	if err != nil || len(png512Data) < 8 || !bytes.HasPrefix(png512Data, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("expected valid 512x512 PNG at %s: err=%v", png512Path, err)
	}
}
