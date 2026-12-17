package markdown

import "testing"

func TestDiffBlocksWithShiftTopShiftReportsZeroSuffixStart(t *testing.T) {
	prev := []Block{{ID: "b0", Hash: "same", StartLine: 1, EndLine: 1}}
	next := []Block{{ID: "b0", Hash: "same", StartLine: 3, EndLine: 3}}

	patches, suffixStart, lineDelta := DiffBlocksWithShift(prev, next)
	if len(patches) != 0 {
		t.Fatalf("patches = %+v, want none for identical block hashes", patches)
	}
	if suffixStart != 0 || lineDelta != 2 {
		t.Fatalf("shift metadata = (suffixStart=%d, lineDelta=%d), want (0, 2)", suffixStart, lineDelta)
	}
}
