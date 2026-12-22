package assoc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/crueber/downright/assets/brand"
)

// DesktopFileName is the freedesktop.org desktop entry filename for Downright.
const DesktopFileName = "downright.desktop"

// DesktopMimeTypes lists the MIME types handled by Downright on Linux.
var DesktopMimeTypes = []string{"text/markdown", "text/x-markdown"}

// BuildDesktopEntry generates a freedesktop.org .desktop file pointing at execPath.
func BuildDesktopEntry(execPath string) string {
	escaped := escapeDesktopExecArg(execPath)
	mimes := strings.Join(DesktopMimeTypes, ";") + ";"
	return strings.Join([]string{
		"[Desktop Entry]",
		"Type=Application",
		"Name=Downright",
		"GenericName=Markdown Viewer and Editor",
		"Comment=Snappy offline Markdown viewer and editor",
		"Keywords=markdown;md;viewer;editor;notes;preview;docs;documentation;writing;prose;split;",
		fmt.Sprintf(`Exec="%s" %%F`, escaped),
		"Icon=downright",
		"Terminal=false",
		"Categories=Utility;TextEditor;Office;",
		"MimeType=" + mimes,
		"StartupNotify=true",
		"StartupWMClass=downright",
		"",
	}, "\n")
}

func escapeDesktopExecArg(arg string) string {
	r := strings.NewReplacer(
		`\`, `\\`,
		`"`, `\"`,
		`$`, `\$`,
		"`", "\\`",
	)
	return r.Replace(arg)
}

// ParseMimeAppsDefault extracts the configured default desktop ID for mimeType
// from the [Default Applications] section of a mimeapps.list file.
func ParseMimeAppsDefault(content, mimeType string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	inDefault := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			inDefault = strings.EqualFold(line, "[Default Applications]")
			continue
		}
		if !inDefault {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if strings.TrimSpace(key) == mimeType {
			return strings.TrimSpace(val)
		}
	}
	return ""
}

// UpsertMimeAppsDefault updates or inserts [Default Applications] mappings
// for each MIME type in mimeTypes to point to desktopID, preserving unrelated
// sections, comments, and keys.
func UpsertMimeAppsDefault(content, desktopID string, mimeTypes []string) string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(normalized, "\n")
	// Drop trailing empty element caused by a final newline so we don't grow blank lines.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	wanted := make(map[string]bool, len(mimeTypes))
	for _, mt := range mimeTypes {
		wanted[mt] = true
	}
	written := make(map[string]bool, len(mimeTypes))

	out := make([]string, 0, len(lines)+len(mimeTypes)+2)
	foundSection := false
	inDefault := false

	flushRemaining := func() {
		for _, mt := range mimeTypes {
			if !written[mt] {
				out = append(out, mt+"="+desktopID)
				written[mt] = true
			}
		}
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			if inDefault {
				flushRemaining()
				inDefault = false
			}
			if strings.EqualFold(trimmed, "[Default Applications]") {
				foundSection = true
				inDefault = true
			}
			out = append(out, raw)
			continue
		}

		if inDefault && trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, ";") {
			if key, _, ok := strings.Cut(trimmed, "="); ok {
				k := strings.TrimSpace(key)
				if wanted[k] {
					if !written[k] {
						out = append(out, k+"="+desktopID)
						written[k] = true
					}
					continue
				}
			}
		}

		out = append(out, raw)
	}

	if inDefault {
		flushRemaining()
	} else if !foundSection {
		if len(out) > 0 && out[len(out)-1] != "" {
			out = append(out, "")
		}
		out = append(out, "[Default Applications]")
		flushRemaining()
	}

	return strings.Join(out, "\n") + "\n"
}

// InstallDesktopIcons installs Downright's scalable SVG, 256x256 PNG, and 512x512 PNG icons
// into XDG hicolor icon theme directories beneath dataHome.
func InstallDesktopIcons(dataHome string) error {
	icons := []struct {
		rel  string
		data []byte
	}{
		{filepath.Join("icons", "hicolor", "scalable", "apps", "downright.svg"), brand.IconSVG},
		{filepath.Join("icons", "hicolor", "256x256", "apps", "downright.png"), brand.Icon256PNG},
		{filepath.Join("icons", "hicolor", "512x512", "apps", "downright.png"), brand.Icon512PNG},
	}
	for _, ic := range icons {
		if err := writeFileAtomic(filepath.Join(dataHome, ic.rel), ic.data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
