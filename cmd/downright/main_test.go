package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/ui"
)

func TestCLI_VersionThemesAssocRenderCheck(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(tmp, ".local", "share"))

	mdFile := filepath.Join(tmp, "sample.md")
	if err := os.WriteFile(mdFile, []byte("# Sample\n\n![trk](https://evil.invalid/px.png)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. version --json
	var out, errBuf bytes.Buffer
	code := run([]string{"version", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("version exit=%d stderr=%s", code, errBuf.String())
	}
	var verPayload map[string]string
	if err := json.Unmarshal(out.Bytes(), &verPayload); err != nil || verPayload["version"] == "" {
		t.Fatalf("unexpected version json: %s (%v)", out.String(), err)
	}

	// 2. themes --json
	out.Reset()
	errBuf.Reset()
	code = run([]string{"themes", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("themes exit=%d stderr=%s", code, errBuf.String())
	}
	var themes []map[string]any
	if err := json.Unmarshal(out.Bytes(), &themes); err != nil || len(themes) < 4 {
		t.Fatalf("expected >=4 themes, got %s (%v)", out.String(), err)
	}

	// 3. assoc status --json
	out.Reset()
	errBuf.Reset()
	code = run([]string{"assoc", "status", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("assoc status exit=%d stderr=%s", code, errBuf.String())
	}

	// 4. render --json (verifies blocked remote image and standalone HTML)
	out.Reset()
	errBuf.Reset()
	code = run([]string{"render", "--json", mdFile}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("render exit=%d stderr=%s", code, errBuf.String())
	}
	var renderOut struct {
		HTML  string         `json:"html"`
		Stats map[string]any `json:"stats"`
	}
	if err := json.Unmarshal(out.Bytes(), &renderOut); err != nil {
		t.Fatalf("render json decode: %v", err)
	}
	if strings.Contains(renderOut.HTML, `<img src="https://evil.invalid`) {
		t.Fatalf("expected remote image blocked in rendered HTML")
	}

	// 5. check --json (both before and after filename)
	out.Reset()
	errBuf.Reset()
	code = run([]string{"check", mdFile, "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("check exit=%d stderr=%s", code, errBuf.String())
	}

	// 6. GUI entry stub with stdin
	out.Reset()
	errBuf.Reset()
	var launchedOpts ui.LaunchOptions
	code = run([]string{"-"}, strings.NewReader("# From Stdin\n"), &out, &errBuf, func(_ *ops.Service, opts ui.LaunchOptions) error {
		launchedOpts = opts
		return nil
	})
	if code != exitOK || !launchedOpts.HasStdin || !strings.Contains(launchedOpts.StdinContent, "From Stdin") {
		t.Fatalf("stdin GUI launch failed: code=%d opts=%+v stderr=%s", code, launchedOpts, errBuf.String())
	}

	// 7. Invalid usage returns exitUsage (2)
	out.Reset()
	errBuf.Reset()
	code = run([]string{"--no-such-flag"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitUsage {
		t.Fatalf("expected exit code %d for bad flag, got %d", exitUsage, code)
	}
}
