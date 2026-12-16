//go:build windows

package assoc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	winProgID             = "Downright.Markdown"
	winAppName            = "Downright"
	winCapabilitiesPath   = `Software\Downright\Capabilities`
	winFileAssocPath      = `Software\Downright\Capabilities\FileAssociations`
	winClassesProgIDPath  = `Software\Classes\` + winProgID
	winRegisteredAppsPath = `Software\RegisteredApplications`
	winUserChoicePath     = `Software\Microsoft\Windows\CurrentVersion\Explorer\FileExts\.md\UserChoice`
	winSettingsURI        = "ms-settings:defaultapps?registeredAppUser=Downright"
)

func queryWindowsHandler() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, winUserChoicePath, registry.QUERY_VALUE)
	if err == nil {
		defer k.Close()
		if val, _, err := k.GetStringValue("ProgId"); err == nil && val != "" {
			return val
		}
	}
	k2, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes\.md`, registry.QUERY_VALUE)
	if err == nil {
		defer k2.Close()
		if val, _, err := k2.GetStringValue(""); err == nil && val != "" {
			return val
		}
	}
	return ""
}

func getStatus() Status {
	handler := queryWindowsHandler()
	isDefault := strings.EqualFold(handler, winProgID)
	msg := "No default Markdown handler is configured."
	if isDefault {
		msg = "Downright is the default Markdown handler on Windows."
	} else if handler != "" {
		msg = fmt.Sprintf("Current default handler for .md is %s.", handler)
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

	if err := writeWindowsProgID(exePath); err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Failed to register Windows ProgID: %v", err),
			Status:  st,
		}
	}

	if err := writeWindowsCapabilities(); err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Failed to register Windows capabilities: %v", err),
			Status:  st,
		}
	}

	st := getStatus()
	if st.IsDefault {
		return RegisterResult{
			Success:   true,
			IsDefault: true,
			Message:   "Downright is already the default Markdown handler on Windows.",
			Status:    st,
		}
	}

	opened := openWindowsDefaultAppsSettings()
	msg := "Registered Downright file capabilities in HKCU. Please choose Downright in Windows Default Apps settings."
	if !opened {
		msg = "Registered Downright file capabilities in HKCU. Open Windows Default Apps settings to set Downright as default."
	}
	return RegisterResult{
		Success:              true,
		IsDefault:            false,
		OpenedSystemSettings: opened,
		Message:              msg,
		Status:               st,
	}
}

func writeWindowsProgID(exePath string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, winClassesProgIDPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	if err := k.SetStringValue("", "Markdown Document"); err != nil {
		_ = k.Close()
		return err
	}
	if err := k.SetStringValue("FriendlyTypeName", "Markdown Document"); err != nil {
		_ = k.Close()
		return err
	}
	_ = k.Close()

	iconKey, _, err := registry.CreateKey(registry.CURRENT_USER, winClassesProgIDPath+`\DefaultIcon`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	if err := iconKey.SetStringValue("", fmt.Sprintf("%s,0", exePath)); err != nil {
		_ = iconKey.Close()
		return err
	}
	_ = iconKey.Close()

	cmdKey, _, err := registry.CreateKey(registry.CURRENT_USER, winClassesProgIDPath+`\shell\open\command`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	if err := cmdKey.SetStringValue("", fmt.Sprintf(`"%s" "%%1"`, exePath)); err != nil {
		_ = cmdKey.Close()
		return err
	}
	_ = cmdKey.Close()

	for _, ext := range Extensions {
		owKey, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Classes\`+ext+`\OpenWithProgids`, registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = owKey.SetStringValue(winProgID, "")
		_ = owKey.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func writeWindowsCapabilities() error {
	capKey, _, err := registry.CreateKey(registry.CURRENT_USER, winCapabilitiesPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	if err := capKey.SetStringValue("ApplicationName", winAppName); err != nil {
		_ = capKey.Close()
		return err
	}
	if err := capKey.SetStringValue("ApplicationDescription", "Native Markdown viewer and editor"); err != nil {
		_ = capKey.Close()
		return err
	}
	_ = capKey.Close()

	assocKey, _, err := registry.CreateKey(registry.CURRENT_USER, winFileAssocPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	for _, ext := range Extensions {
		if err := assocKey.SetStringValue(ext, winProgID); err != nil {
			_ = assocKey.Close()
			return err
		}
	}
	_ = assocKey.Close()

	regApps, _, err := registry.CreateKey(registry.CURRENT_USER, winRegisteredAppsPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer regApps.Close()
	return regApps.SetStringValue(winAppName, winCapabilitiesPath)
}

func openWindowsDefaultAppsSettings() bool {
	if err := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", winSettingsURI).Start(); err == nil {
		return true
	}
	return exec.Command("cmd", "/c", "start", "", winSettingsURI).Start() == nil
}
