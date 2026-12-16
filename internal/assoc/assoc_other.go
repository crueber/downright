//go:build !darwin && !linux && !windows

package assoc

import "runtime"

func getStatus() Status {
	return Status{
		Supported:  false,
		IsDefault:  false,
		Extensions: extensionsCopy(),
		Platform:   runtime.GOOS,
		Message:    "Default file association management is not supported on this platform.",
	}
}

func register() RegisterResult {
	st := getStatus()
	return RegisterResult{
		Success: false,
		Message: st.Message,
		Status:  st,
	}
}
