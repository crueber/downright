//go:build race

package markdown

// raceDetectorEnabled reports whether the Go race detector is active for this
// test binary. Wall-clock speed budgets are not meaningful under -race because
// instrumentation multiplies render time roughly 100x.
const raceDetectorEnabled = true
