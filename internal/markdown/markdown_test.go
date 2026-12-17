package markdown

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func defaultOpts() Options {
	return Options{
		DocID:        "doc-1",
		Frontmatter:  true,
		Callouts:     true,
		Math:         true,
		Mermaid:      true,
		RawHTML:      "escaped",
		RemoteImages: false,
	}
}

func TestRenderGFMCalloutsMathMermaidHighlight(t *testing.T) {
	src := `---
title: Architecture Spec
author: Downright Team
tags: [go, markdown]
---

# Overview

Paragraph with **bold**, ~~strike~~, and inline math $E = mc^2$ and ` + "`$notmath$`" + `.

> [!NOTE]
> Read carefully before deploying.

> [!CAUTION] Immediate check
> Verify backups first.

` + "```go\npackage main\n// comment\nfunc main() {\n\tprintln(\"hi\", 42)\n}\n```" + `

` + "```mermaid\nflowchart LR\n  A[Edit] --> B[Render]\n```" + `

$$
\frac{a}{b} = c
$$

| Col A | Col B |
| :--- | ---: |
| left | right |

- [x] Done task
- [ ] Open task

See footnote[^1].

[^1]: Footnote body text.
`

	res := Render(src, defaultOpts())

	// Frontmatter block + exact line offsets
	if len(res.Blocks) < 8 {
		t.Fatalf("expected >= 8 blocks, got %d", len(res.Blocks))
	}
	if res.Blocks[0].StartLine != 1 || res.Blocks[0].EndLine != 5 {
		t.Fatalf("frontmatter lines = (%d,%d), want (1,5)", res.Blocks[0].StartLine, res.Blocks[0].EndLine)
	}
	if !strings.Contains(res.Blocks[0].HTML, "Architecture Spec") {
		t.Fatalf("frontmatter HTML missing title: %s", res.Blocks[0].HTML)
	}

	// Heading TOC and line offset after 5-line frontmatter + blank line = line 7
	if len(res.TOC) != 1 || res.TOC[0].ID != "overview" || res.TOC[0].LineStart != 7 {
		t.Fatalf("unexpected TOC: %+v", res.TOC)
	}
	if res.Blocks[1].StartLine != 7 {
		t.Fatalf("heading StartLine = %d, want 7", res.Blocks[1].StartLine)
	}

	// When Frontmatter=false, line offsets for heading MUST still be 7!
	noFMOpts := defaultOpts()
	noFMOpts.Frontmatter = false
	resNoFM := Render(src, noFMOpts)
	if len(resNoFM.TOC) != 1 || resNoFM.TOC[0].LineStart != 7 {
		t.Fatalf("TOC LineStart with Frontmatter=false = %+v, want 7", resNoFM.TOC)
	}

	// Callouts
	if !strings.Contains(res.HTML, `dr-callout-note`) || !strings.Contains(res.HTML, `dr-callout-caution`) {
		t.Fatalf("missing callouts in HTML: %s", res.HTML)
	}
	if !strings.Contains(res.HTML, "Immediate check") {
		t.Fatalf("missing inline callout remainder text")
	}

	// Syntax highlighting classes
	for _, cls := range []string{`tok-kw`, `tok-str`, `tok-num`, `tok-cm`} {
		if !strings.Contains(res.HTML, cls) {
			t.Errorf("missing chroma token class %q in HTML", cls)
		}
	}

	// Math & non-math code span
	if !res.Stats.HasMath {
		t.Errorf("expected Stats.HasMath = true")
	}
	if !strings.Contains(res.HTML, `class="dr-math-inline" data-tex="E = mc^2"`) {
		t.Errorf("missing inline math span: %s", res.HTML)
	}
	if !strings.Contains(res.HTML, `class="dr-math-block"`) {
		t.Errorf("missing block math div")
	}
	if !strings.Contains(res.HTML, `<code>$notmath$</code>`) {
		t.Errorf("code span containing $ was corrupted")
	}

	// Mermaid
	if !res.Stats.HasMermaid || !strings.Contains(res.HTML, `class="dr-mermaid-pending"`) {
		t.Errorf("missing mermaid pending block")
	}

	// Footnote & table
	if !strings.Contains(res.HTML, `class="dr-table-wrap"`) || !strings.Contains(res.HTML, `class="dr-footnotes"`) {
		t.Errorf("missing table wrap or footnotes aside")
	}
	if !strings.Contains(res.HTML, `type="checkbox"`) {
		t.Errorf("missing GFM task list checkbox")
	}
}

func TestSecurityXSSAndRemoteImages(t *testing.T) {
	payloads := `
<script>alert(1)</script>

Hello <img src="x" onerror="alert(1)"> and <svg onload="alert(1)"><circle/></svg>.

[evil](javascript:alert(1)) and [obf](java	script:alert(1)) and <a href="javascript:alert(2)">rawlink</a>.

![tracker](https://tracker.evil.com/pixel.png)
![proto](//tracker.evil.com/proto.png)
<img src="https://tracker.evil.com/raw-pixel.png" alt="raw">

![local](./img.png)

<details><summary>Expand</summary>Safe details</details>
`

	// 1. Escaped mode
	escOpts := defaultOpts()
	escOpts.RawHTML = "escaped"
	escOpts.RemoteImages = false
	escRes := Render(payloads, escOpts)

	assertNoXSS(t, escRes.HTML, true)
	if !strings.Contains(escRes.HTML, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Errorf("escaped mode did not escape <script> tag")
	}
	if escRes.Stats.RemoteImagesBlocked < 2 {
		t.Errorf("expected >= 2 blocked remote markdown images, got %d", escRes.Stats.RemoteImagesBlocked)
	}
	if strings.Contains(escRes.HTML, `<img src="https://`) || strings.Contains(escRes.HTML, `<img src="//`) {
		t.Errorf("escaped mode leaked remote <img> tag: %s", escRes.HTML)
	}
	if !strings.Contains(escRes.HTML, `/__downright_asset__?doc=doc-1&amp;path=.%2Fimg.png`) &&
		!strings.Contains(escRes.HTML, `/__downright_asset__?doc=doc-1&path=.%2Fimg.png`) {
		t.Errorf("local image not rewritten to /__downright_asset__: %s", escRes.HTML)
	}

	// 2. Sanitized mode
	sanOpts := defaultOpts()
	sanOpts.RawHTML = "sanitized"
	sanOpts.RemoteImages = false
	sanRes := Render(payloads, sanOpts)

	assertNoXSS(t, sanRes.HTML, false)
	if strings.Contains(sanRes.HTML, `<img src="https://`) || strings.Contains(sanRes.HTML, `<img src="//`) {
		t.Errorf("sanitized mode leaked remote <img> tag: %s", sanRes.HTML)
	}
	if sanRes.Stats.RemoteImagesBlocked != 3 {
		t.Errorf("expected 3 blocked remote images (2 md + 1 raw <img>), got %d", sanRes.Stats.RemoteImagesBlocked)
	}
	if !strings.Contains(sanRes.HTML, "<details ") || !strings.Contains(sanRes.HTML, "<summary>Expand</summary>") {
		t.Errorf("sanitized mode stripped safe <details><summary>: %s", sanRes.HTML)
	}
	// Ensure user <svg> was stripped while trusted .dr-blocked-img SVG remains
	if strings.Contains(sanRes.HTML, "<circle") {
		t.Errorf("user <svg> content survived sanitization")
	}
}

func assertNoXSS(t *testing.T, rendered string, escapedMode bool) {
	t.Helper()
	lower := strings.ToLower(rendered)
	for _, bad := range []string{"<script", "<img src=\"x\"", "<svg onload", `href="javascript:`} {
		if strings.Contains(lower, bad) {
			t.Fatalf("XSS payload %q survived unescaped in output:\n%s", bad, rendered)
		}
	}
	if !escapedMode {
		for _, bad := range []string{"onerror=", "onload=", "javascript:"} {
			if strings.Contains(lower, bad) {
				t.Fatalf("XSS attribute/scheme %q survived sanitization:\n%s", bad, rendered)
			}
		}
	}
}

func TestChunking30Blocks(t *testing.T) {
	var sb strings.Builder
	for i := 1; i <= 65; i++ {
		fmt.Fprintf(&sb, "Paragraph number %d.\n\n", i)
	}
	res := Render(sb.String(), defaultOpts())
	if len(res.Blocks) != 65 {
		t.Fatalf("Blocks = %d, want 65", len(res.Blocks))
	}
	if len(res.Chunks) != 3 {
		t.Fatalf("Chunks = %d, want 3", len(res.Chunks))
	}
	if len(res.Chunks[0].Blocks) != 30 || len(res.Chunks[1].Blocks) != 30 || len(res.Chunks[2].Blocks) != 5 {
		t.Fatalf("unexpected chunk sizes: %d, %d, %d", len(res.Chunks[0].Blocks), len(res.Chunks[1].Blocks), len(res.Chunks[2].Blocks))
	}
	if strings.Count(res.HTML, `<section class="dr-chunk"`) != 3 {
		t.Fatalf("expected 3 dr-chunk sections in HTML")
	}
}

func TestDiffBlocks(t *testing.T) {
	opts := defaultOpts()
	doc1 := Render("# Title\n\nAlpha\n\nBeta\n\nGamma\n", opts)
	doc2 := Render("# Title\n\nAlpha\n\nBeta updated\n\nGamma\n", opts)

	patches := DiffBlocks(doc1.Blocks, doc2.Blocks)
	if len(patches) != 1 || patches[0].Op != "replace" || patches[0].Index != 2 {
		t.Fatalf("expected single replace at index 2, got %+v", patches)
	}

	// Insert
	doc3 := Render("# Title\n\nInserted\n\nAlpha\n\nBeta\n\nGamma\n", opts)
	patchesIns := DiffBlocks(doc1.Blocks, doc3.Blocks)
	if len(patchesIns) != 1 || patchesIns[0].Op != "insert" || patchesIns[0].Index != 1 {
		t.Fatalf("expected single insert at index 1, got %+v", patchesIns)
	}

	// Remove
	doc4 := Render("# Title\n\nBeta\n\nGamma\n", opts)
	patchesRem := DiffBlocks(doc1.Blocks, doc4.Blocks)
	if len(patchesRem) != 1 || patchesRem[0].Op != "remove" || patchesRem[0].Index != 1 {
		t.Fatalf("expected single remove at index 1, got %+v", patchesRem)
	}

	// Identical
	if p := DiffBlocks(doc1.Blocks, doc1.Blocks); len(p) != 0 {
		t.Fatalf("expected 0 patches for identical blocks, got %+v", p)
	}
}

func TestDiffBlocksWithShift(t *testing.T) {
	base := "# Top\n\nAlpha paragraph.\n\nBeta paragraph.\n"
	insertedPara := "# Top\n\nAlpha paragraph.\n\nMiddle inserted.\n\nBeta paragraph.\n"
	blankLineAdded := "# Top\n\nAlpha paragraph.\n\n\nBeta paragraph.\n"
	deletedPara := "# Top\n\nBeta paragraph.\n"

	docBase := Render(base, defaultOpts())
	docIns := Render(insertedPara, defaultOpts())
	patches, suffixStart, delta := DiffBlocksWithShift(docBase.Blocks, docIns.Blocks)
	if len(patches) != 1 || patches[0].Op != "insert" || patches[0].Index != 2 {
		t.Fatalf("expected 1 insert at index 2, got %+v", patches)
	}
	if suffixStart != 3 || delta <= 0 {
		t.Fatalf("expected suffixStart=3 and positive lineDelta, got suffixStart=%d delta=%d", suffixStart, delta)
	}

	docBlank := Render(blankLineAdded, defaultOpts())
	patchesBlank, suffixBlank, deltaBlank := DiffBlocksWithShift(docBase.Blocks, docBlank.Blocks)
	if len(patchesBlank) != 0 {
		t.Fatalf("expected 0 patches for blank line insertion, got %+v", patchesBlank)
	}
	if suffixBlank != 2 || deltaBlank != 1 {
		t.Fatalf("expected suffixStart=2 delta=1 for blank line insertion, got suffix=%d delta=%d", suffixBlank, deltaBlank)
	}

	docDel := Render(deletedPara, defaultOpts())
	patchesDel, suffixDel, deltaDel := DiffBlocksWithShift(docBase.Blocks, docDel.Blocks)
	if len(patchesDel) != 1 || patchesDel[0].Op != "remove" {
		t.Fatalf("expected 1 remove patch, got %+v", patchesDel)
	}
	if suffixDel != 1 || deltaDel >= 0 {
		t.Fatalf("expected suffixStart=1 and negative lineDelta, got suffix=%d delta=%d", suffixDel, deltaDel)
	}
}

func TestSearchAndExportHTML(t *testing.T) {
	src := "# Heading\nFirst line with Needle here.\nSecond line.\nAnother NEEDLE on line 4."
	matches := Search(src, "needle")
	if len(matches) != 2 {
		t.Fatalf("Search matches = %d, want 2", len(matches))
	}
	if matches[0].Line != 2 || matches[1].Line != 4 {
		t.Fatalf("unexpected match lines: %+v", matches)
	}

	res := Render(src, defaultOpts())
	exported := ExportHTML("My <Doc>", res, map[string]string{
		"--dr-bg":   "#FAF8F4",
		"--dr-text": "#1C1B18",
	}, "sans", "static", 720)
	if !strings.Contains(exported, "<title>My &lt;Doc&gt;</title>") {
		t.Fatalf("exported title not escaped")
	}
	if !strings.Contains(exported, "--dr-bg: #FAF8F4;") || !strings.Contains(exported, `data-prose="sans"`) {
		t.Fatalf("exported HTML missing tokens or prose setting")
	}
	if strings.Contains(exported, "http://") || strings.Contains(exported, "https://") {
		t.Fatalf("exported HTML should be 100%% offline without external URLs")
	}
}

func TestConcurrentRenderRace(t *testing.T) {
	src := "# Concurrent\n\n> [!TIP]\n> Thread safe.\n\n```go\nfunc f() int { return 1 }\n```\n"
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			opts := defaultOpts()
			if id%2 == 0 {
				opts.RawHTML = "sanitized"
			}
			res := Render(src, opts)
			if len(res.Blocks) != 3 {
				t.Errorf("unexpected block count %d", len(res.Blocks))
			}
		}(i)
	}
	wg.Wait()
}

func generate500KBMarkdown() string {
	const section = `## Section Heading Performance Check

Downright parses and renders large technical specifications with **zero external runtime dependencies**, ` + "`inline code`" + `, [reference links](https://example.com/spec), and inline math $O(n \log n)$.

> [!NOTE]
> Block-level incremental diffing keeps preview updates instantaneous even on multi-hundred-kilobyte documents.

` + "```go\npackage engine\n\n// ComputeHash hashes block HTML deterministically.\nfunc ComputeHash(b []byte) uint64 {\n\tvar h uint64 = 14695981039346656037\n\tfor _, c := range b {\n\t\th = (h ^ uint64(c)) * 1099511628211\n\t}\n\treturn h\n}\n```\n\n" + `| Metric | Target | Status |
| :--- | :--- | ---: |
| Parse 500 KB | < 50 ms | Pass |
| Remote Images | Blocked | Safe |

- [x] Pure Go AST parser
- [ ] Optional user custom CSS

`
	var sb strings.Builder
	sb.Grow(520 * 1024)
	sb.WriteString("---\ntitle: 500KB Stress Benchmark\nversion: 1\n---\n\n")
	for sb.Len() < 500*1024 {
		sb.WriteString(section)
	}
	return sb.String()
}

// render500KBBudget is the hard limit for parsing, sanitizing, and rendering a
// 500 KB Markdown document.
const render500KBBudget = 50 * time.Millisecond

func render500KBBudgetDuration(t *testing.T) time.Duration {
	t.Helper()
	raw := strings.TrimSpace(os.Getenv("DOWNRIGHT_PERF_BUDGET_MS"))
	if raw == "" {
		return render500KBBudget
	}
	ms, err := strconv.Atoi(raw)
	if err != nil || ms <= 0 {
		t.Fatalf("DOWNRIGHT_PERF_BUDGET_MS=%q must be a positive integer", raw)
	}
	return time.Duration(ms) * time.Millisecond
}

func TestRender500KBUnder50ms(t *testing.T) {
	doc := generate500KBMarkdown()
	opts := defaultOpts()
	budget := render500KBBudgetDuration(t)

	// Warm up shared lexer/regex/sanitizer caches with the full document shape
	// so the measured pass reflects steady-state interactive performance.
	// Skip the extra full render under -race: instrumentation makes the budget
	// unmeasurable and roughly doubles an already slow instrumented test.
	if !raceDetectorEnabled {
		warm := Render(doc, opts)
		if warm.Stats.Blocks == 0 {
			t.Fatal("warmup 500KB render produced 0 blocks")
		}
	}

	samples := 1
	if !raceDetectorEnabled {
		samples = 5
	}
	var res RenderResult
	var elapsed time.Duration
	var bestParseMs float64
	best := time.Duration(1<<63 - 1)
	for i := 0; i < samples; i++ {
		start := time.Now()
		res = Render(doc, opts)
		sample := time.Since(start)
		if sample < best {
			best = sample
			bestParseMs = res.ParseMs
		}
		elapsed = best
	}

	if res.Stats.Bytes < 500*1024 {
		t.Fatalf("generated doc bytes = %d, want >= 512000", res.Stats.Bytes)
	}
	if res.Stats.Blocks == 0 {
		t.Fatal("500KB render produced 0 blocks")
	}
	if raceDetectorEnabled {
		t.Logf("race detector enabled: skipping 500KB render timing gate (measured %.1f ms, ParseMs %.1f ms); the <50 ms budget is enforced without -race by this test and scripts/check-perf.sh",
			float64(elapsed)/float64(time.Millisecond), bestParseMs)
		return
	}
	if best >= budget {
		t.Fatalf("500KB Markdown render budget exceeded: best of %d took %.1f ms (ParseMs %.1f ms), budget is < %.0f ms (bytes=%d, blocks=%d)",
			samples, float64(best)/float64(time.Millisecond), bestParseMs,
			float64(budget)/float64(time.Millisecond), res.Stats.Bytes, res.Stats.Blocks)
	}
	t.Logf("500KB Markdown render: best of %d %.1f ms (budget < %.0f ms, bytes=%d, blocks=%d)",
		samples, float64(best)/float64(time.Millisecond),
		float64(budget)/float64(time.Millisecond), res.Stats.Bytes, res.Stats.Blocks)
}

func BenchmarkRender500KB(b *testing.B) {
	doc := generate500KBMarkdown()
	opts := defaultOpts()
	b.SetBytes(int64(len(doc)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		res := Render(doc, opts)
		if res.Stats.Blocks == 0 {
			b.Fatal("empty render")
		}
	}
}
