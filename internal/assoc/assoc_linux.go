//go:build linux

package assoc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func xdgDataHome() (string, error) {
	if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share"), nil
}

func xdgConfigHome() (string, error) {
	if v := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); v != "" {
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config"), nil
}

func queryLinuxDefaultHandler() string {
	if xdgMime, err := exec.LookPath("xdg-mime"); err == nil {
		out, err := exec.Command(xdgMime, "query", "default", "text/markdown").Output()
		if err == nil {
			if handler := strings.TrimSpace(string(out)); handler != "" {
				return handler
			}
		}
	}
	cfgHome, err := xdgConfigHome()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(cfgHome, "mimeapps.list"))
	if err != nil {
		return ""
	}
	for _, mt := range DesktopMimeTypes {
		if h := ParseMimeAppsDefault(string(data), mt); h != "" {
			return h
		}
	}
	return ""
}

func getStatus() Status {
	handler := queryLinuxDefaultHandler()
	isDefault := handler == DesktopFileName
	msg := "No default Markdown handler is configured."
	if isDefault {
		msg = "Downright is the default Markdown handler."
	} else if handler != "" {
		msg = fmt.Sprintf("Current default Markdown handler is %s.", handler)
	}
	return Status{
		Supported:      true,
		IsDefault:      isDefault,
		CurrentHandler: handler,
		Extensions:     extensionsCopy(),
		Platform:       runtime.GOOS,
		Message:        msg,
	}
}

func register() RegisterResult {
	exePath, err := os.Executable()
	if err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Unable to locate executable path: %v", err),
			Status:  st,
		}
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}

	dataHome, err := xdgDataHome()
	if err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Unable to locate XDG_DATA_HOME: %v", err),
			Status:  st,
		}
	}
	cfgHome, err := xdgConfigHome()
	if err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Unable to locate XDG_CONFIG_HOME: %v", err),
			Status:  st,
		}
	}

	appsDir := filepath.Join(dataHome, "applications")
	desktopPath := filepath.Join(appsDir, DesktopFileName)
	if err := writeFileAtomic(desktopPath, []byte(BuildDesktopEntry(exePath)), 0o644); err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Failed to write desktop entry: %v", err),
			Status:  st,
		}
	}

	if xdgMime, err := exec.LookPath("xdg-mime"); err == nil {
		args := append([]string{"default", DesktopFileName}, DesktopMimeTypes...)
		_ = exec.Command(xdgMime, args...).Run()
	}

	mimeAppsPath := filepath.Join(cfgHome, "mimeapps.list")
	existing, err := os.ReadFile(mimeAppsPath)
	if err != nil && !os.IsNotExist(err) {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Failed to read mimeapps.list: %v", err),
			Status:  st,
		}
	}
	updated := UpsertMimeAppsDefault(string(existing), DesktopFileName, DesktopMimeTypes)
	if err := writeFileAtomic(mimeAppsPath, []byte(updated), 0o644); err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Failed to update mimeapps.list: %v", err),
			Status:  st,
		}
	}

	if updateDB, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command(updateDB, appsDir).Run()
	}

	st := getStatus()
	return RegisterResult{
		Success:   true,
		IsDefault: st.IsDefault,
		Message:   "Registered desktop entry and updated default Markdown MIME associations.",
		Status:    st,
	}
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
