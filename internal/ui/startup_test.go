package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenStartupTargetsReportsFailures(t *testing.T) {
	appSvc, svc, root := newTestAppService(t)

	validPath := filepath.Join(root, "valid.md")
	pngPath := filepath.Join(root, "photo.png")
	missingPath := filepath.Join(root, "missing.md")
	if err := os.WriteFile(validPath, []byte("# Valid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pngPath, []byte{0x89, 'P', 'N', 'G'}, 0o644); err != nil {
		t.Fatal(err)
	}

	handled, notice := openStartupTargets(svc, LaunchOptions{Files: []string{missingPath}})
	if handled {
		t.Fatal("missing startup file must not count as designated-doc handled")
	}
	if !strings.Contains(notice, "missing.md") || !strings.Contains(notice, "Unable to open") {
		t.Fatalf("unexpected missing-file notice: %q", notice)
	}

	handled, notice = openStartupTargets(svc, LaunchOptions{Files: []string{pngPath}})
	if handled {
		t.Fatal("unsupported startup file must not count as designated-doc handled")
	}
	if !strings.Contains(notice, "photo.png") {
		t.Fatalf("unexpected unsupported-file notice: %q", notice)
	}

	handled, notice = openStartupTargets(svc, LaunchOptions{Files: []string{validPath, missingPath}})
	if !handled {
		t.Fatal("valid startup file should count as designated-doc handled")
	}
	if !strings.Contains(notice, "missing.md") {
		t.Fatalf("expected notice for failed sibling file, got %q", notice)
	}

	handled, notice = openStartupTargets(svc, LaunchOptions{HasStdin: true, StdinTitle: "stdin.md", StdinContent: "# Piped\n"})
	if !handled || notice != "" {
		t.Fatalf("stdin startup = (handled=%v notice=%q), want (true, empty)", handled, notice)
	}

	dir := filepath.Join(root, "folder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Folder\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	handled, notice = openStartupTargets(svc, LaunchOptions{Files: []string{dir}})
	if !handled || notice != "" {
		t.Fatalf("folder startup = (handled=%v notice=%q), want (true, empty)", handled, notice)
	}

	appSvc.SetStartupNotice("Unable to open missing.md")
	if got := appSvc.GetInitialState().StartupNotice; got != "Unable to open missing.md" {
		t.Fatalf("InitialState.StartupNotice = %q", got)
	}
}
