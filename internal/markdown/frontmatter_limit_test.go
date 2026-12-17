package markdown

import (
	"fmt"
	"strings"
	"testing"
)

func TestFrontmatterYAMLSizeAndEntryCaps(t *testing.T) {
	t.Run("oversized YAML skipped", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("---\n")
		for i := 0; b.Len() <= maxFrontmatterBytes+256; i++ {
			fmt.Fprintf(&b, "key%d: %s\n", i, strings.Repeat("x", 64))
		}
		b.WriteString("---\n# Body\n")
		res := Render(b.String(), Options{Frontmatter: true, RawHTML: "escaped"})
		if strings.Contains(res.HTML, "dr-frontmatter") {
			t.Fatalf("oversized frontmatter was parsed and rendered")
		}
		if !strings.Contains(res.HTML, "Body") {
			t.Fatalf("body missing after oversized frontmatter was skipped")
		}
	})

	t.Run("too many entries skipped", func(t *testing.T) {
		var b strings.Builder
		b.WriteString("---\n")
		for i := 0; i < maxFrontmatterEntries+5; i++ {
			fmt.Fprintf(&b, "k%d: v\n", i)
		}
		b.WriteString("---\n# Body\n")
		res := Render(b.String(), Options{Frontmatter: true, RawHTML: "escaped"})
		if strings.Contains(res.HTML, "dr-frontmatter") {
			t.Fatalf("frontmatter with too many entries was parsed and rendered")
		}
	})
}
