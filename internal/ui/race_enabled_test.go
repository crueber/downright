//go:build race

package ui

// raceDetectorEnabled reports whether the Go race detector is active for this
// test binary. Wall-clock startup budgets are skipped under -race because
// race instrumentation and parallel package tests multiply startup latency.
const raceDetectorEnabled = true
