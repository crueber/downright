package updater

import (
	"path/filepath"
	"strings"
)

// DetectManagedInstall reports whether exePath appears to be managed by an
// external package manager (Homebrew, Snap, Flatpak, or Linux system package)
// where in-app self-update must be disabled.
func DetectManagedInstall(exePath string) (managed bool, by string) {
	if strings.TrimSpace(exePath) == "" {
		return false, ""
	}
	p := filepath.ToSlash(filepath.Clean(exePath))
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		rp := filepath.ToSlash(filepath.Clean(resolved))
		if m, b := matchManagedPath(rp); m {
			return true, b
		}
	}
	return matchManagedPath(p)
}

func matchManagedPath(p string) (bool, string) {
	if strings.Contains(p, "/Cellar/") ||
		strings.HasPrefix(p, "/opt/homebrew/") ||
		strings.Contains(p, "/homebrew/Caskroom/") ||
		strings.Contains(p, "/Caskroom/") {
		return true, "Homebrew"
	}
	if strings.HasPrefix(p, "/snap/") {
		return true, "Snap"
	}
	if strings.HasPrefix(p, "/app/") {
		return true, "Flatpak"
	}
	if strings.HasPrefix(p, "/usr/bin/") || p == "/usr/bin" {
		return true, "system package"
	}
	return false, ""
}
