package ops

import (
	"fmt"
	"strings"
)

// StressDocument generates a deterministic ~420 KB realistic Markdown corpus
// containing frontmatter, headings, callouts, code blocks, tables, math, and
// task lists for long-document rendering and scroll-latency testing.
func StressDocument() string {
	var b strings.Builder
	b.Grow(435 * 1024)

	b.WriteString(`---
title: "400 KB Stress Test Corpus (Chunked DOM Rendering)"
author: "Downright Benchmark Suite"
status: "Stress Benchmark"
updated: "2026-12-16"
tags: [benchmark, stress-test, chunked-dom]
---

# 400 KB Long-Document Stress Benchmark

This document is synthetically generated at **~420 KB** (~6,500+ lines) to validate instant parsing, 30-block ` + "`contain: style`" + ` DOM chunking with ` + "`overflow-anchor: none`" + `, full-document search, TOC jump accuracy, and smooth scrollbar dragging.

> [!TIP]
> Open **Find** (` + "`Cmd/Ctrl+F`" + `) and search for ` + "`Section 48`" + ` or ` + "`VerifyChunk`" + ` to verify instant navigation across the full document.

`)

	const sectionCount = 360
	for i := 1; i <= sectionCount; i++ {
		fmt.Fprintf(&b, "## Section %d: Chunked Block Pipeline & Latency Guardrails\n\n", i)
		fmt.Fprintf(&b,
			"In chunk **#%d**, Downright groups blocks into 30-block section boundaries with eager layout (`contain: style`). "+
				"When dragging the scrollbar from line 1 to line 6,500, document `scrollHeight` stays invariant (`overflow-anchor: none`) "+
				"while preserving native browser text selection, copy-paste fidelity, and exact AST line anchors (`data-line-start`). "+
				"Incremental updates only re-hash modified blocks (`fnv64a`), avoiding full-document DOM thrashing.\n\n", i)
		fmt.Fprintf(&b,
			"Additional verification prose for **Section %d**: atomic saves write to a sibling temporary file, flush via `fsync`, "+
				"and atomically rename over the canonical `.md` file on disk while preserving permissions and original `LF`/`CRLF` endings. "+
				"The security boundary strips unsafe HTML tags and blocks external image URLs unless the operator explicitly opts in.\n\n", i)

		if i%4 == 0 {
			fmt.Fprintf(&b, "> [!NOTE]\n> Checkpoint #%d: All `data-line-start` anchors remain monotonically ordered with $O(\\log N)$ lookup overhead.\n\n", i)
		}

		if i%3 == 0 {
			fmt.Fprintf(&b, "```go\nfunc VerifyChunk%d(blocks []Block) bool {\n    // Ensure deterministic line span and zero layout drift\n    for idx, b := range blocks {\n        if b.EndLine < b.StartLine || idx < 0 {\n            return false\n        }\n    }\n    return true\n}\n```\n\n", i)
		}

		if i%6 == 0 {
			fmt.Fprintf(&b, "| Checkpoint | Chunk Size | Parse Time | Scroll p99 |\n| :--- | :---: | :---: | ---: |\n| Batch %d-A | 30 blocks | `0.4 ms` | `1.9 ms` |\n| Batch %d-B | 30 blocks | `0.5 ms` | `2.1 ms` |\n| Batch %d-C | 30 blocks | `0.4 ms` | `1.8 ms` |\n\n", i, i, i)
		}

		fmt.Fprintf(&b, "- [x] Chunk #%d parsed and hashed cleanly\n- [ ] Stress-scroll verified through section #%d\n\n", i, i)
	}

	return b.String()
}
