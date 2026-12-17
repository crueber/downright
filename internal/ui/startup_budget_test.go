package ui

import (
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/crueber/downright/internal/ops"
)

// coreStartupBudget is the hard limit for the headless core startup path.
const coreStartupBudget = 250 * time.Millisecond

// TestCoreStartupBudgetUnder250ms gates the headless core startup path against
// the <250 ms cold-start budget.
//
// Measured scope: ops.NewService (config load, recent history, theme manager
// and fs watcher, recovery/document manager, updater client construction)
// followed by AppService.GetInitialState (bootstrap config/themes/recent,
// file-association status, and initial Welcome document hydration). Each sample
// uses a fresh temp config/theme/recovery directory.
//
// Not measured: Wails application creation, native WebView process launch
// (Cocoa/WebKit or GTK/WebKitGTK), and frontend bundle load/first paint. Those
// require a real GUI session and cannot be measured headlessly in CI.
// TODO: add an end-to-end GUI startup benchmark on desktop runners to cover the
// native window and frontend phases of the cold-start budget.
func TestCoreStartupBudgetUnder250ms(t *testing.T) {
	run := func() time.Duration {
		root := t.TempDir()
		if canonical, err := filepath.EvalSymlinks(root); err == nil {
			root = canonical
		}
		start := time.Now()
		svc, err := ops.NewService(ops.ServiceOptions{
			ConfigPath:     filepath.Join(root, "config.toml"),
			ThemesDir:      filepath.Join(root, "themes"),
			RecoveryDir:    filepath.Join(root, "recovery"),
			ExecutablePath: "/Applications/Downright.app/Contents/MacOS/Downright",
			SkipRestart:    true,
		})
		if err != nil {
			t.Fatalf("ops.NewService failed: %v", err)
		}
		state := NewAppService(svc).GetInitialState()
		elapsed := time.Since(start)
		if err := svc.Close(); err != nil {
			t.Fatalf("ops.Service.Close failed: %v", err)
		}
		if len(state.Tabs) == 0 {
			t.Fatal("initial state has no hydrated tabs")
		}
		return elapsed
	}

	// Warm up process-level regex, lexer, sanitizer, and filesystem caches with
	// an unmeasured startup; measured samples still use fresh temp directories.
	if !raceDetectorEnabled {
		_ = run()
	}

	samples := 3
	if raceDetectorEnabled {
		samples = 1
	}
	durations := make([]time.Duration, samples)
	for i := range durations {
		durations[i] = run()
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	median := durations[samples/2]
	if raceDetectorEnabled {
		t.Logf("race detector enabled: skipping core startup timing gate (measured %.1f ms, samples %v); budget < %.0f ms enforced without -race",
			float64(median)/float64(time.Millisecond), durations, float64(coreStartupBudget)/float64(time.Millisecond))
		return
	}
	t.Logf("core startup (headless, excludes native WebView/frontend): median %.1f ms, samples %v (budget < %.0f ms)",
		float64(median)/float64(time.Millisecond), durations, float64(coreStartupBudget)/float64(time.Millisecond))
	if median >= coreStartupBudget {
		t.Fatalf("core startup budget exceeded: median %.1f ms (%v), budget is < %.0f ms; see notes in this test for measured scope",
			float64(median)/float64(time.Millisecond), durations, float64(coreStartupBudget)/float64(time.Millisecond))
	}
}
