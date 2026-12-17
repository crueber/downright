// Package markdown renders Markdown documents into chunked, line-mapped,
// security-hardened HTML blocks with syntax highlighting, callouts, math, and mermaid support.
package markdown

import (
	"fmt"
	"html"
	"sort"
	"strings"

	"github.com/crueber/downright/internal/theme"
)

// Options controls optional Markdown extensions and security behavior for Render.
type Options struct {
	DocID        string `json:"docId"`
	Frontmatter  bool   `json:"frontmatter"`
	Callouts     bool   `json:"callouts"`
	Math         bool   `json:"math"`
	Mermaid      bool   `json:"mermaid"`
	RawHTML      string `json:"rawHtml"` // "escaped" | "sanitized"
	RemoteImages bool   `json:"remoteImages"`
}

// TOCItem represents a heading entry extracted for the table of contents outline.
type TOCItem struct {
	ID        string `json:"id"`
	Level     int    `json:"level"`
	Text      string `json:"text"`
	LineStart int    `json:"lineStart"`
}

// Block represents one top-level rendered AST block with source line mapping and content hash.
type Block struct {
	ID        string `json:"id"`
	Hash      string `json:"hash"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	HTML      string `json:"html"`
}

// Chunk groups up to 30 consecutive Blocks inside a <section class="dr-chunk"> container.
type Chunk struct {
	Index     int     `json:"index"`
	StartLine int     `json:"startLine"`
	EndLine   int     `json:"endLine"`
	HTML      string  `json:"html"`
	Blocks    []Block `json:"blocks"`
}

// BlockPatch describes a single sequential DOM patch operation transforming prev blocks into next blocks.
type BlockPatch struct {
	Op    string `json:"op"` // "replace" | "insert" | "remove"
	Index int    `json:"index"`
	Block *Block `json:"block,omitempty"`
}

// Stats summarizes document metrics and security/extension findings from a Render pass.
type Stats struct {
	Lines               int  `json:"lines"`
	Words               int  `json:"words"`
	Bytes               int  `json:"bytes"`
	Blocks              int  `json:"blocks"`
	ReadMinutes         int  `json:"readMinutes"`
	RemoteImagesBlocked int  `json:"remoteImagesBlocked"`
	HasMath             bool `json:"hasMath"`
	HasMermaid          bool `json:"hasMermaid"`
}

// RenderResult is the complete output returned by Render.
type RenderResult struct {
	HTML    string    `json:"html"`
	Chunks  []Chunk   `json:"chunks"`
	Blocks  []Block   `json:"blocks"`
	TOC     []TOCItem `json:"toc"`
	Stats   Stats     `json:"stats"`
	ParseMs float64   `json:"parseMs"`
}

// SearchMatch represents a case-insensitive text match within raw Markdown content.
type SearchMatch struct {
	Index   int    `json:"index"`
	Line    int    `json:"line"`
	Snippet string `json:"snippet"`
}

// DiffBlocks computes a minimal ordered sequence of BlockPatch operations that
// transforms prev into next by matching common prefix and suffix block hashes.
func DiffBlocks(prev, next []Block) []BlockPatch {
	patches, _, _ := DiffBlocksWithShift(prev, next)
	return patches
}

// DiffBlocksWithShift computes minimal ordered BlockPatch operations plus the
// first unchanged suffix block index (in next) and its 1-based line shift delta.
func DiffBlocksWithShift(prev, next []Block) (patches []BlockPatch, suffixStart int, lineDelta int) {
	prefix := 0
	for prefix < len(prev) && prefix < len(next) && prev[prefix].Hash == next[prefix].Hash {
		prefix++
	}

	prevEnd := len(prev) - 1
	nextEnd := len(next) - 1
	for prevEnd >= prefix && nextEnd >= prefix && prev[prevEnd].Hash == next[nextEnd].Hash {
		prevEnd--
		nextEnd--
	}

	prevMidLen := prevEnd - prefix + 1
	if prevMidLen < 0 {
		prevMidLen = 0
	}
	nextMidLen := nextEnd - prefix + 1
	if nextMidLen < 0 {
		nextMidLen = 0
	}

	if prevMidLen == 0 && nextMidLen == 0 {
		limit := min(len(prev), len(next))
		for i := 0; i < limit; i++ {
			if prev[i].StartLine != next[i].StartLine {
				return []BlockPatch{}, i, next[i].StartLine - prev[i].StartLine
			}
		}
		return []BlockPatch{}, 0, 0
	}

	patches = make([]BlockPatch, 0, max(prevMidLen, nextMidLen))
	common := min(prevMidLen, nextMidLen)
	for i := 0; i < common; i++ {
		b := next[prefix+i]
		patches = append(patches, BlockPatch{
			Op:    "replace",
			Index: prefix + i,
			Block: &b,
		})
	}
	for i := common; i < nextMidLen; i++ {
		b := next[prefix+i]
		patches = append(patches, BlockPatch{
			Op:    "insert",
			Index: prefix + i,
			Block: &b,
		})
	}
	for i := common; i < prevMidLen; i++ {
		patches = append(patches, BlockPatch{
			Op:    "remove",
			Index: prefix + nextMidLen,
		})
	}

	if prevEnd+1 < len(prev) && nextEnd+1 < len(next) {
		suffixStart = nextEnd + 1
		lineDelta = next[nextEnd+1].StartLine - prev[prevEnd+1].StartLine
	}
	return patches, suffixStart, lineDelta
}

const (
	maxSearchMatches = 2000
	snippetRadius    = 48
)

// Search performs a case-insensitive substring search in content, returning up to 2000 matches
// with byte index, 1-based line number, and a line-scoped snippet.
func Search(content, query string) []SearchMatch {
	q := strings.TrimSpace(query)
	if q == "" || content == "" {
		return []SearchMatch{}
	}

	lowerContent := strings.ToLower(content)
	lowerQ := strings.ToLower(q)
	if len(lowerContent) != len(content) {
		// Fallback if Unicode case-folding changed byte lengths so indices always stay valid in content.
		return searchUnicodeFallback(content, q)
	}

	matches := make([]SearchMatch, 0, 16)
	pos := 0
	line := 1
	lastLineStart := 0

	for pos <= len(lowerContent) && len(matches) < maxSearchMatches {
		idx := strings.Index(lowerContent[pos:], lowerQ)
		if idx < 0 {
			break
		}
		absIdx := pos + idx
		// Advance line counter between pos and absIdx
		for i := pos; i < absIdx; i++ {
			if content[i] == '\n' {
				line++
				lastLineStart = i + 1
			}
		}
		lineEnd := strings.IndexByte(content[absIdx:], '\n')
		if lineEnd < 0 {
			lineEnd = len(content)
		} else {
			lineEnd += absIdx
		}

		matches = append(matches, SearchMatch{
			Index:   absIdx,
			Line:    line,
			Snippet: extractSnippet(content[lastLineStart:lineEnd], absIdx-lastLineStart, len(lowerQ)),
		})
		pos = absIdx + len(lowerQ)
		for i := absIdx; i < pos && i < len(content); i++ {
			if content[i] == '\n' {
				line++
				lastLineStart = i + 1
			}
		}
	}
	return matches
}

func searchUnicodeFallback(content, query string) []SearchMatch {
	lines := strings.Split(content, "\n")
	lowerQ := strings.ToLower(query)
	matches := make([]SearchMatch, 0, 16)
	byteOffset := 0
	for i, lineText := range lines {
		lowerLine := strings.ToLower(lineText)
		if idx := strings.Index(lowerLine, lowerQ); idx >= 0 {
			matches = append(matches, SearchMatch{
				Index:   byteOffset,
				Line:    i + 1,
				Snippet: strings.TrimSpace(lineText),
			})
			if len(matches) >= maxSearchMatches {
				break
			}
		}
		byteOffset += len(lineText) + 1
	}
	return matches
}

func extractSnippet(line string, relIdx, matchLen int) string {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) <= snippetRadius*2+matchLen {
		return trimmed
	}
	start := max(0, relIdx-snippetRadius)
	end := min(len(line), relIdx+matchLen+snippetRadius)
	// Snap to valid UTF-8 rune boundaries
	for start > 0 && (line[start]&0xC0) == 0x80 {
		start--
	}
	for end < len(line) && (line[end]&0xC0) == 0x80 {
		end++
	}
	out := strings.TrimSpace(line[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(line) {
		out += "…"
	}
	return out
}

// exportCSPMeta locks standalone exports to offline styles and raster data images only:
// no scripts, no remote network fetches, no frames/objects, and no form actions.
const exportCSPMeta = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src data:; style-src 'unsafe-inline'; script-src 'none'; connect-src 'none'; font-src 'none'; object-src 'none'; frame-src 'none'; base-uri 'none'; form-action 'none'">` + "\n"

// ExportHTML builds a self-contained, 100% offline standalone HTML document styled with the given theme tokens.
func ExportHTML(title string, res RenderResult, themeTokens map[string]string, proseFont, viewerWidth string, viewerMaxWidth int) string {
	if strings.TrimSpace(title) == "" {
		title = "Downright Export"
	}
	if proseFont != "sans" {
		proseFont = "serif"
	}
	if viewerWidth != "fluid" {
		viewerWidth = "static"
	}
	if viewerMaxWidth < 540 {
		viewerMaxWidth = 700
	} else if viewerMaxWidth > 1060 {
		viewerMaxWidth = 1060
	}

	var b strings.Builder
	b.Grow(len(res.HTML) + 4096)

	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\" data-prose=\"")
	b.WriteString(proseFont)
	b.WriteString("\" data-viewer-width=\"")
	b.WriteString(viewerWidth)
	b.WriteString("\">\n<head>\n<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString(exportCSPMeta)
	b.WriteString("<title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title>\n<style>\n:root {\n")

	// Emit allowlisted theme CSS variables in deterministic order with strict sanitization.
	keys := make([]string, 0, len(themeTokens))
	for k := range themeTokens {
		if theme.IsSemanticTokenKey(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := theme.SanitizeTokenValue(themeTokens[k])
		if v == "" {
			continue
		}
		fmt.Fprintf(&b, "  %s: %s;\n", k, v)
	}
	fmt.Fprintf(&b, "  --dr-viewer-max-width: %dpx;\n", viewerMaxWidth)
	b.WriteString(`  --font-sans: -apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif;
  --font-serif: "Iowan Old Style", "Charter", Georgia, serif;
  --font-mono: ui-monospace, SFMono-Regular, "SF Mono", Menlo, Consolas, monospace;
  --prose-body-font: var(--font-serif);
}
html[data-prose="sans"] { --prose-body-font: var(--font-sans); }
*, *::before, *::after { box-sizing: border-box; }
body {
  margin: 0;
  padding: 40px 24px 80px;
  background: var(--dr-bg, #FAF8F4);
  color: var(--dr-text, #1C1B18);
  font-family: var(--prose-body-font);
  -webkit-font-smoothing: antialiased;
}
.dr-prose {
  max-width: var(--dr-viewer-max-width, 700px);
  margin: 0 auto;
  font-size: 17px;
  line-height: 1.72;
  overflow-wrap: break-word;
}
html[data-viewer-width="fluid"] .dr-prose { max-width: none; width: 100%; }
.dr-prose h1, .dr-prose h2, .dr-prose h3, .dr-prose h4, .dr-prose h5, .dr-prose h6 {
  font-family: var(--font-serif);
  letter-spacing: -0.015em;
  line-height: 1.24;
  margin-top: 1.9em;
  margin-bottom: 0.6em;
}
.dr-prose h1 { font-size: 2.05em; margin-top: 0.25em; }
.dr-prose h2 { font-size: 1.45em; padding-bottom: 0.3em; border-bottom: 1px solid var(--dr-border-subtle, #EAE5DA); }
.dr-prose p { margin: 0 0 1.2em; }
.dr-prose a { color: var(--dr-accent, #8C3B2B); text-underline-offset: 3px; }
.dr-prose hr { border: none; height: 1px; background: var(--dr-border, #DDD7CB); margin: 2.4em auto; width: 42%; }
.dr-prose blockquote { margin: 1.5em 0; padding: 0.2em 0 0.2em 1.35em; border-left: 3px solid var(--dr-border, #DDD7CB); color: var(--dr-muted, #59564E); font-style: italic; }
.dr-frontmatter { margin: 0 0 2.1em; padding: 14px 18px; background: var(--dr-surface-2, #F1EDE4); border: 1px solid var(--dr-border-subtle, #EAE5DA); border-radius: 8px; font-family: var(--font-sans); }
.dr-fm-header { font-size: 10.5px; font-weight: 700; letter-spacing: 0.1em; text-transform: uppercase; color: var(--dr-muted, #59564E); margin-bottom: 10px; }
.dr-fm-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(210px, 1fr)); gap: 6px 18px; }
.dr-fm-row { display: flex; gap: 8px; font-size: 12.5px; }
.dr-fm-key { font-family: var(--font-mono); color: var(--dr-muted, #59564E); min-width: 68px; }
.dr-callout { margin: 1.5em 0; padding: 13px 16px; border-left: 3px solid var(--dr-note, #2B5B84); background: var(--dr-note-bg, rgba(43,91,132,0.06)); border-radius: 0 8px 8px 0; font-family: var(--font-sans); font-size: 0.92em; }
.dr-callout-title { display: flex; align-items: center; gap: 7px; font-size: 11.5px; font-weight: 700; letter-spacing: 0.06em; margin-bottom: 6px; color: var(--dr-note, #2B5B84); }
.dr-callout-tip { border-left-color: var(--dr-tip, #2A6F4E); background: var(--dr-tip-bg, rgba(42,111,78,0.06)); }
.dr-callout-tip .dr-callout-title { color: var(--dr-tip, #2A6F4E); }
.dr-callout-important { border-left-color: var(--dr-important, #6B3FA0); background: var(--dr-important-bg, rgba(107,63,160,0.06)); }
.dr-callout-important .dr-callout-title { color: var(--dr-important, #6B3FA0); }
.dr-callout-warning { border-left-color: var(--dr-warning, #92540A); background: var(--dr-warning-bg, rgba(146,84,10,0.07)); }
.dr-callout-warning .dr-callout-title { color: var(--dr-warning, #92540A); }
.dr-callout-caution { border-left-color: var(--dr-caution, #A62626); background: var(--dr-caution-bg, rgba(166,38,38,0.07)); }
.dr-callout-caution .dr-callout-title { color: var(--dr-caution, #A62626); }
.dr-inline-code, .dr-prose :not(pre) > code { font-family: var(--font-mono); font-size: 0.84em; padding: 0.14em 0.38em; border-radius: 4px; background: var(--dr-code-bg, #F3EFE6); border: 1px solid var(--dr-border-subtle, #EAE5DA); }
.dr-code-wrap { margin: 1.5em 0; border-radius: 8px; border: 1px solid var(--dr-border-subtle, #EAE5DA); background: var(--dr-code-bg, #F3EFE6); overflow: hidden; }
.dr-code-head { display: flex; justify-content: flex-end; padding: 5px 12px; border-bottom: 1px solid var(--dr-border-subtle, #EAE5DA); background: var(--dr-surface-2, #F1EDE4); }
.dr-code-lang { font-family: var(--font-mono); font-size: 10.5px; font-weight: 600; text-transform: uppercase; letter-spacing: 0.08em; color: var(--dr-muted, #59564E); }
pre.dr-code { margin: 0; padding: 14px 16px; overflow-x: auto; font-family: var(--font-mono); font-size: 0.81em; line-height: 1.62; }
.tok-kw { color: var(--tok-kw, #8C3B2B); font-weight: 600; }
.tok-str { color: var(--tok-str, #2A6F4E); }
.tok-num { color: var(--tok-num, #7C4D12); }
.tok-cm { color: var(--tok-cm, #6E6A61); font-style: italic; }
.tok-type { color: var(--tok-type, #2B5B84); }
.tok-add { color: var(--tok-add, #1E6B3A); }
.tok-del { color: var(--tok-del, #A62626); }
.dr-table-wrap { margin: 1.55em 0; overflow-x: auto; border: 1px solid var(--dr-border-subtle, #EAE5DA); border-radius: 8px; }
.dr-table-wrap table { width: 100%; border-collapse: collapse; font-family: var(--font-sans); font-size: 0.86em; }
.dr-table-wrap th { background: var(--dr-surface-2, #F1EDE4); font-weight: 650; padding: 9px 13px; border-bottom: 1px solid var(--dr-border, #DDD7CB); }
.dr-table-wrap td { padding: 8px 13px; border-bottom: 1px solid var(--dr-border-subtle, #EAE5DA); }
.dr-math-block, .dr-mermaid-pending { margin: 1.55em 0; padding: 16px 20px; background: var(--dr-surface-2, #F1EDE4); border: 1px solid var(--dr-border-subtle, #EAE5DA); border-radius: 8px; }
.dr-blocked-img { display: inline-flex; align-items: center; gap: 9px; padding: 10px 14px; border-radius: 8px; border: 1px dashed var(--dr-border, #DDD7CB); background: var(--dr-surface-2, #F1EDE4); font-family: var(--font-sans); font-size: 0.83em; color: var(--dr-muted, #59564E); }
.dr-escaped-html { margin: 1.2em 0; padding: 11px 14px; border-radius: 7px; border: 1px solid var(--dr-border-subtle, #EAE5DA); background: var(--dr-code-bg, #F3EFE6); font-family: var(--font-mono); font-size: 0.8em; overflow-x: auto; }
.dr-escaped-tag { display: inline-block; margin-right: 8px; padding: 1px 6px; border-radius: 4px; background: var(--dr-accent-soft, rgba(140,59,43,0.1)); color: var(--dr-accent, #8C3B2B); font-family: var(--font-sans); font-size: 10px; font-weight: 700; }
.dr-footnotes { margin-top: 2.8em; padding-top: 1.1em; border-top: 1px solid var(--dr-border, #DDD7CB); font-size: 0.86em; color: var(--dr-muted, #59564E); }
</style>
</head>
<body>
<main class="dr-prose">
`)
	b.WriteString(res.HTML)
	b.WriteString("\n</main>\n</body>\n</html>\n")
	return b.String()
}
