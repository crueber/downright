//go:build darwin

package assoc

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/ebitengine/purego"
)

const (
	darwinBundleID        = "us.crueber.downright"
	darwinMarkdownUTI     = "net.daringfireball.markdown"
	kCFStringEncodingUTF8 = uint32(0x08000100)
	kLSRolesEditor        = uint32(0x00000004)
	kLSRolesAll           = uint32(0xFFFFFFFF)
	coreFoundationPath    = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	coreServicesPath      = "/System/Library/Frameworks/CoreServices.framework/CoreServices"
)

type darwinLS struct {
	once sync.Once
	err  error

	cfStringCreateWithCString          func(alloc uintptr, cStr string, encoding uint32) uintptr
	cfStringGetCString                 func(theString uintptr, buffer *byte, bufferSize int64, encoding uint32) uint8
	cfRelease                          func(cf uintptr)
	lsCopyDefaultRoleHandlerForContent func(inContentType uintptr, inRole uint32) uintptr
	lsSetDefaultRoleHandlerForContent  func(inContentType uintptr, inRole uint32, inHandlerBundleID uintptr) int32
}

var ls darwinLS

func (d *darwinLS) init() error {
	d.once.Do(func() {
		cfHandle, err := purego.Dlopen(coreFoundationPath, purego.RTLD_LAZY)
		if err != nil {
			d.err = fmt.Errorf("load CoreFoundation: %w", err)
			return
		}
		csHandle, err := purego.Dlopen(coreServicesPath, purego.RTLD_LAZY)
		if err != nil {
			d.err = fmt.Errorf("load CoreServices: %w", err)
			return
		}

		if err := registerSym(&d.cfStringCreateWithCString, cfHandle, "CFStringCreateWithCString"); err != nil {
			d.err = err
			return
		}
		if err := registerSym(&d.cfStringGetCString, cfHandle, "CFStringGetCString"); err != nil {
			d.err = err
			return
		}
		if err := registerSym(&d.cfRelease, cfHandle, "CFRelease"); err != nil {
			d.err = err
			return
		}
		if err := registerSym(&d.lsCopyDefaultRoleHandlerForContent, csHandle, "LSCopyDefaultRoleHandlerForContentType"); err != nil {
			d.err = err
			return
		}
		if err := registerSym(&d.lsSetDefaultRoleHandlerForContent, csHandle, "LSSetDefaultRoleHandlerForContentType"); err != nil {
			d.err = err
			return
		}
	})
	return d.err
}

func registerSym(fptr any, handle uintptr, name string) error {
	sym, err := purego.Dlsym(handle, name)
	if err != nil {
		return fmt.Errorf("resolve symbol %s: %w", name, err)
	}
	purego.RegisterFunc(fptr, sym)
	return nil
}

func (d *darwinLS) makeCFString(s string) uintptr {
	if d.cfStringCreateWithCString == nil {
		return 0
	}
	return d.cfStringCreateWithCString(0, s, kCFStringEncodingUTF8)
}

func (d *darwinLS) releaseCF(ref uintptr) {
	if ref != 0 && d.cfRelease != nil {
		d.cfRelease(ref)
	}
}

func (d *darwinLS) goString(cfStr uintptr) string {
	if cfStr == 0 || d.cfStringGetCString == nil {
		return ""
	}
	buf := make([]byte, 1024)
	if d.cfStringGetCString(cfStr, &buf[0], int64(len(buf)), kCFStringEncodingUTF8) == 0 {
		return ""
	}
	if idx := bytes.IndexByte(buf, 0); idx >= 0 {
		return string(buf[:idx])
	}
	return string(buf)
}

func currentDefaultHandlerDarwin() (string, error) {
	if err := ls.init(); err != nil {
		return "", err
	}
	utiRef := ls.makeCFString(darwinMarkdownUTI)
	if utiRef == 0 {
		return "", fmt.Errorf("failed to create CFString for UTI %s", darwinMarkdownUTI)
	}
	defer ls.releaseCF(utiRef)

	handlerRef := ls.lsCopyDefaultRoleHandlerForContent(utiRef, kLSRolesEditor)
	if handlerRef == 0 {
		handlerRef = ls.lsCopyDefaultRoleHandlerForContent(utiRef, kLSRolesAll)
	}
	if handlerRef == 0 {
		return "", nil
	}
	defer ls.releaseCF(handlerRef)

	return ls.goString(handlerRef), nil
}

func inMacAppBundle() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	return strings.Contains(exe, ".app/Contents/MacOS/")
}

func getStatus() Status {
	status := Status{
		Supported:  true,
		Extensions: extensionsCopy(),
		Platform:   runtime.GOOS,
	}

	handler, err := currentDefaultHandlerDarwin()
	if err != nil {
		status.Supported = false
		status.Message = fmt.Sprintf("Unable to query macOS LaunchServices: %v", err)
		return status
	}

	status.CurrentHandler = handler
	status.IsDefault = strings.EqualFold(handler, darwinBundleID)
	switch {
	case status.IsDefault:
		status.Message = "Downright is the default Markdown handler on macOS."
	case !inMacAppBundle():
		if handler == "" {
			status.Message = "Running outside a .app bundle; no default Markdown handler reported."
		} else {
			status.Message = fmt.Sprintf("Current default handler is %s (bundle registration requires Downright.app).", handler)
		}
	case handler == "":
		status.Message = "No default Markdown handler is currently configured."
	default:
		status.Message = fmt.Sprintf("Current default Markdown handler is %s.", handler)
	}
	return status
}

func register() RegisterResult {
	if err := ls.init(); err != nil {
		st := getStatus()
		return RegisterResult{
			Success: false,
			Message: fmt.Sprintf("Unable to initialize macOS LaunchServices: %v", err),
			Status:  st,
		}
	}

	if !inMacAppBundle() {
		st := getStatus()
		return RegisterResult{
			Success:   false,
			IsDefault: st.IsDefault,
			Message:   "Default handler registration on macOS requires running from an installed Downright.app bundle.",
			Status:    st,
		}
	}

	utiRef := ls.makeCFString(darwinMarkdownUTI)
	bundleRef := ls.makeCFString(darwinBundleID)
	if utiRef == 0 || bundleRef == 0 {
		ls.releaseCF(utiRef)
		ls.releaseCF(bundleRef)
		st := getStatus()
		return RegisterResult{
			Success:   false,
			IsDefault: st.IsDefault,
			Message:   "Failed to allocate LaunchServices string parameters.",
			Status:    st,
		}
	}
	defer ls.releaseCF(utiRef)
	defer ls.releaseCF(bundleRef)

	osStatus := ls.lsSetDefaultRoleHandlerForContent(utiRef, kLSRolesAll, bundleRef)
	st := getStatus()
	if osStatus != 0 {
		return RegisterResult{
			Success:   false,
			IsDefault: st.IsDefault,
			Message:   fmt.Sprintf("LaunchServices rejected default handler registration (OSStatus %d).", osStatus),
			Status:    st,
		}
	}

	return RegisterResult{
		Success:   st.IsDefault,
		IsDefault: st.IsDefault,
		Message:   "Downright is now registered as the default Markdown handler on macOS.",
		Status:    st,
	}
}
