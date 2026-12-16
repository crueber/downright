// Package assoc manages default Markdown file associations across macOS,
// Linux, and Windows using pure-Go OS mechanisms (no CGO).
package assoc

// Extensions lists the Markdown file extensions associated with Downright.
var Extensions = []string{".md", ".markdown", ".mdown", ".mkd"}

// Status describes whether Downright is currently the default handler for
// Markdown files on this platform.
type Status struct {
	Supported      bool     `json:"supported"`
	IsDefault      bool     `json:"isDefault"`
	CurrentHandler string   `json:"currentHandler"`
	Extensions     []string `json:"extensions"`
	Platform       string   `json:"platform"`
	Message        string   `json:"message"`
}

// RegisterResult describes the outcome of attempting to register Downright as
// the default Markdown handler.
type RegisterResult struct {
	Success              bool   `json:"success"`
	IsDefault            bool   `json:"isDefault"`
	OpenedSystemSettings bool   `json:"openedSystemSettings"`
	Message              string `json:"message"`
	Status               Status `json:"status"`
}

// GetStatus reports the current Markdown file association status for this OS.
func GetStatus() Status {
	return getStatus()
}

// Register registers Downright for Markdown file extensions and attempts to set
// it as the default handler where supported by the OS.
func Register() RegisterResult {
	return register()
}

func extensionsCopy() []string {
	out := make([]string, len(Extensions))
	copy(out, Extensions)
	return out
}
