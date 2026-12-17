//go:build !race

package markdown

// raceDetectorEnabled reports whether the Go race detector is active for this
// test binary. Speed budgets are enforced when it is false.
const raceDetectorEnabled = false
