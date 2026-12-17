//go:build !race

package ui

// raceDetectorEnabled reports whether the Go race detector is active for this
// test binary. Cold-start budgets are enforced when false.
const raceDetectorEnabled = false
