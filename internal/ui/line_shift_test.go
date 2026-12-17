package ui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/config"
)

func TestRenderDocumentTopLineShiftPreservesZeroSuffixMetadataInJSON(t *testing.T) {
	appSvc, svc, _ := newTestAppService(t)
	initial := "# Title\n\nBody paragraph.\n"
	view, err := svc.OpenStdin("shift.md", initial)
	if err != nil {
		t.Fatal(err)
	}
	shifted := "\n\n" + initial
	res, err := appSvc.RenderDocument(view.Document.ID, shifted, config.Default(), false)
	if err != nil {
		t.Fatalf("RenderDocument failed: %v", err)
	}
	if !res.Incremental {
		t.Fatalf("expected incremental render result")
	}
	if len(res.Patches) != 0 {
		t.Fatalf("expected no block patches for identical hashes, got %+v", res.Patches)
	}
	if res.LineShiftAfter != 0 || res.LineShiftDelta != 2 {
		t.Fatalf("shift metadata = (after=%d, delta=%d), want (0, 2)", res.LineShiftAfter, res.LineShiftDelta)
	}
	raw, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	payload := string(raw)
	if !strings.Contains(payload, `"lineShiftAfter":0`) {
		t.Fatalf("zero-valued lineShiftAfter omitted from JSON: %s", payload)
	}
	if !strings.Contains(payload, `"lineShiftDelta":2`) {
		t.Fatalf("lineShiftDelta missing from JSON: %s", payload)
	}
}
