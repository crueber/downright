package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/crueber/downright/internal/doc"
	"github.com/crueber/downright/internal/ops"
	"github.com/crueber/downright/internal/ui"
)

func TestStdinSizeLimitRejectsOversizedInput(t *testing.T) {
	big := strings.Repeat("a", doc.MaxDocumentBytes+1)

	t.Run("render", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"render", "-"}, strings.NewReader(big), &out, &errBuf, nil)
		if code != exitErr {
			t.Fatalf("render oversized stdin exit = %d, want %d", code, exitErr)
		}
		if !strings.Contains(errBuf.String(), "maximum document size") {
			t.Fatalf("render stderr missing size error: %q", errBuf.String())
		}
	})

	t.Run("check", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		code := run([]string{"check", "-"}, strings.NewReader(big), &out, &errBuf, nil)
		if code != exitErr {
			t.Fatalf("check oversized stdin exit = %d, want %d", code, exitErr)
		}
		if !strings.Contains(errBuf.String(), "maximum document size") {
			t.Fatalf("check stderr missing size error: %q", errBuf.String())
		}
	})

	t.Run("gui", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		launched := false
		code := run([]string{"-"}, strings.NewReader(big), &out, &errBuf, func(_ *ops.Service, _ ui.LaunchOptions) error {
			launched = true
			return nil
		})
		if code != exitErr || launched {
			t.Fatalf("gui oversized stdin exit=%d launched=%v, want error/unlaunched", code, launched)
		}
		if !strings.Contains(errBuf.String(), "read stdin") {
			t.Fatalf("gui stderr missing read stdin error: %q", errBuf.String())
		}
	})
}
