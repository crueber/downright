package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/config"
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

func setupIsolatedCLIConfig(t *testing.T) (root, cfgPath, recentPath string) {
	t.Helper()
	root = t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(root, ".local", "share"))
	cfgPath, err := config.ConfigPath()
	if err != nil {
		t.Fatalf("ConfigPath failed: %v", err)
	}
	recentPath = filepath.Join(filepath.Dir(cfgPath), "recent.json")
	return root, cfgPath, recentPath
}

func TestCLI_RenderAndCheckDoNotMutateConfigOrRecent(t *testing.T) {
	root, cfgPath, recentPath := setupIsolatedCLIConfig(t)
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := config.Save(cfgPath, config.Default()); err != nil {
		t.Fatal(err)
	}
	recentSeed := `{"schema_version":1,"items":[{"path":"/seed/seed.md","title":"seed.md"}]}` + "\n"
	if err := os.WriteFile(recentPath, []byte(recentSeed), 0o600); err != nil {
		t.Fatal(err)
	}
	configBefore, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	mdFile := filepath.Join(root, "sample.md")
	if err := os.WriteFile(mdFile, []byte("# Sample\n\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"render", "--theme", "charcoal", mdFile}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("render --theme exit=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "#18181B") {
		t.Fatalf("expected charcoal theme token in rendered HTML")
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"check", mdFile}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("check exit=%d stderr=%s", code, errBuf.String())
	}

	configAfter, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(configBefore, configAfter) {
		t.Fatalf("render/check mutated persisted config:\nbefore=%s\nafter=%s", configBefore, configAfter)
	}
	recentAfter, err := os.ReadFile(recentPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(recentAfter) != recentSeed {
		t.Fatalf("render/check mutated recent history: %q", string(recentAfter))
	}
}

func TestCLI_StaticInfoCommandsIgnoreCorruptConfig(t *testing.T) {
	_, cfgPath, _ := setupIsolatedCLIConfig(t)
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("theme = [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"version", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("version with corrupt config exit=%d stderr=%s", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"themes", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("themes with corrupt config exit=%d stderr=%s", code, errBuf.String())
	}
	var themes []map[string]any
	if err := json.Unmarshal(out.Bytes(), &themes); err != nil || len(themes) < 4 {
		t.Fatalf("expected >=4 themes with corrupt config, got %s (%v)", out.String(), err)
	}
}

func TestCLI_RenderOutAtomicPreservesPermissions(t *testing.T) {
	root, _, _ := setupIsolatedCLIConfig(t)
	mdFile := filepath.Join(root, "sample.md")
	if err := os.WriteFile(mdFile, []byte("# Sample\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(root, "existing.html")
	if err := os.WriteFile(outPath, []byte("old content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(outPath, 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"render", mdFile, "--out", outPath}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("render --out exit=%d stderr=%s", code, errBuf.String())
	}
	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("existing export permissions = %o, want 600", got)
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(written), "<!DOCTYPE html>") {
		t.Fatalf("export did not replace destination atomically: %.40q", string(written))
	}

	newPath := filepath.Join(root, "fresh.html")
	out.Reset()
	errBuf.Reset()
	code = run([]string{"render", mdFile, "--out", newPath}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("render --out new exit=%d stderr=%s", code, errBuf.String())
	}
	newInfo, err := os.Stat(newPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := newInfo.Mode().Perm(); got != 0o644 {
		t.Fatalf("new export permissions = %o, want 644", got)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range entries {
		if strings.HasPrefix(ent.Name(), ".downright-export-") {
			t.Fatalf("leftover temp export file %q", ent.Name())
		}
	}
}

func TestCLI_RenderAndCheckBypassRecoverySwaps(t *testing.T) {
	root, cfgPath, _ := setupIsolatedCLIConfig(t)
	mdFile := filepath.Join(root, "article.md")
	if err := os.WriteFile(mdFile, []byte("# Disk Heading\n\nSingle sentence on disk.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	recDir := filepath.Join(filepath.Dir(cfgPath), "recovery")
	if err := os.MkdirAll(recDir, 0o700); err != nil {
		t.Fatal(err)
	}
	swapPath := filepath.Join(recDir, "doc-1.swap.json")
	swapPayload := `{"id":"doc-1","path":` + mustJSONString(t, mdFile) + `,"title":"article.md","kind":"markdown","content":"# Stale Swap Heading\n\none two three four five six seven\n","lineEnding":"LF","updatedAt":"2026-01-01T00:00:00Z"}`
	if err := os.WriteFile(swapPath, []byte(swapPayload), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"render", mdFile}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("render exit=%d stderr=%s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Disk Heading") || strings.Contains(out.String(), "Stale Swap Heading") {
		t.Fatalf("render should read disk content instead of swap buffer:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"check", "--json", mdFile}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitOK {
		t.Fatalf("check exit=%d stderr=%s", code, errBuf.String())
	}
	var report struct {
		Stats struct {
			Words int `json:"words"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal check json: %v (%s)", err, out.String())
	}
	if report.Stats.Words != 7 {
		t.Fatalf("check words = %d, want 7 from disk content (swap had 11)", report.Stats.Words)
	}

	gotSwap, err := os.ReadFile(swapPath)
	if err != nil {
		t.Fatalf("swap file removed by CLI: %v", err)
	}
	if string(gotSwap) != swapPayload {
		t.Fatalf("swap file modified by CLI:\ngot  %s\nwant %s", gotSwap, swapPayload)
	}
}

func mustJSONString(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCLI_UpdateCheckFailsWhenInfoHasError(t *testing.T) {
	setupIsolatedCLIConfig(t)

	origNewService := newService
	t.Cleanup(func() { newService = origNewService })
	newService = func(opts ops.ServiceOptions) (*ops.Service, error) {
		opts.UpdatePubKeyHex = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
		opts.HTTPTransport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			body := `{"tag_name":"v99.0.0","html_url":"https://github.com/crueber/downright/releases/tag/v99.0.0","assets":[]}`
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(body)),
				Request:    req,
			}, nil
		})
		return origNewService(opts)
	}

	var out, errBuf bytes.Buffer
	code := run([]string{"update", "--check"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitErr {
		t.Fatalf("update --check exit = %d, want %d (stdout=%q stderr=%q)", code, exitErr, out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "downright update:") {
		t.Fatalf("expected error on stderr, got %q", errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	code = run([]string{"update", "--check", "--json"}, strings.NewReader(""), &out, &errBuf, nil)
	if code != exitErr {
		t.Fatalf("update --check --json exit = %d, want %d (stdout=%q stderr=%q)", code, exitErr, out.String(), errBuf.String())
	}
	var payload struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal update json: %v (%s)", err, out.String())
	}
	if payload.Error == "" {
		t.Fatalf("expected non-empty error field in JSON payload: %s", out.String())
	}
}
