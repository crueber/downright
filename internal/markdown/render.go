package markdown

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"hash/fnv"
	"html"
	"math"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	ghtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"gopkg.in/yaml.v3"
)

const (
	chunkBlockCount = 30
	// MaxRenderInputBytes defensively caps Render input at 16 MiB (matching
	// doc.MaxDocumentBytes); larger inputs are truncated to their valid UTF-8 prefix.
	MaxRenderInputBytes = 16 << 20
	// maxFrontmatterBytes caps YAML frontmatter parsing to 64 KiB; larger blocks
	// are treated as plain content rather than parsed.
	maxFrontmatterBytes   = 64 << 10
	maxFrontmatterEntries = 256
	maxFrontmatterDepth   = 16
)

var calloutIcons = map[string]string{
	"note":      `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><circle cx="12" cy="12" r="10"/><line x1="12" y1="16" x2="12" y2="12"/><line x1="12" y1="8" x2="12.01" y2="8"/></svg>`,
	"tip":       `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M9 18h6"/><path d="M10 22h4"/><path d="M12 2a7 7 0 0 0-4 12.7V17h8v-2.3A7 7 0 0 0 12 2z"/></svg>`,
	"important": `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`,
	"warning":   `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>`,
	"caution":   `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><polygon points="7.86 2 16.14 2 22 7.86 22 16.14 16.14 22 7.86 22 2 16.14 2 7.86 7.86 2"/><line x1="12" y1="8" x2="12" y2="12"/><line x1="12" y1="16" x2="12.01" y2="16"/></svg>`,
}

var reCalloutPrefix = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:\s+(.*))?$`)

var sharedParser = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
	goldmark.WithParserOptions(
		parser.WithAutoHeadingID(),
		parser.WithBlockParsers(util.Prioritized(&mathBlockParser{}, 700)),
		parser.WithInlineParsers(util.Prioritized(&mathInlineParser{}, 499)),
	),
).Parser()

// Render parses and renders Markdown content into line-mapped HTML blocks, 30-block chunks,
// table of contents items, and security/extension statistics.
func Render(content string, opts Options) RenderResult {
	startTime := time.Now()
	if len(content) > MaxRenderInputBytes {
		content = strings.ToValidUTF8(content[:MaxRenderInputBytes], "")
	}
	if opts.RawHTML != "sanitized" {
		opts.RawHTML = "escaped"
	}

	normalized := normalizeNewlines(content)
	lineStarts := computeLineStarts(normalized)
	words := countWords(normalized)
	readMin := max(1, int(math.Round(float64(words)/220.0)))

	res := RenderResult{
		Chunks: []Chunk{},
		Blocks: []Block{},
		TOC:    []TOCItem{},
		Stats: Stats{
			Lines:       len(lineStarts),
			Words:       words,
			Bytes:       len(normalized),
			ReadMinutes: readMin,
		},
	}

	// 1. Extract optional YAML frontmatter while preserving exact 1-based line offsets.
	fmItems, fmEndLine, bodyStartByte := extractFrontmatter(normalized, lineStarts)
	lineOffset := 0
	if fmEndLine > 0 {
		lineOffset = fmEndLine
		if opts.Frontmatter && len(fmItems) > 0 {
			fmHTML := renderFrontmatterHTML(fmItems)
			res.Blocks = append(res.Blocks, buildBlock(fmHTML, 1, fmEndLine, nil))
		}
	}

	bodyBytes := []byte(normalized[bodyStartByte:])
	bodyLineStarts := computeLineStartsBytes(bodyBytes)

	var nonce string
	if opts.RawHTML == "sanitized" {
		nonce = makeNonce()
	}

	doc := sharedParser.Parse(text.NewReader(bodyBytes))
	preHighlighted := preHighlightCodeBlocks(doc, bodyBytes)

	nr := &drNodeRenderer{
		opts:           opts,
		stats:          &res.Stats,
		nonce:          nonce,
		blockedPlace:   make(map[string]string),
		lexerCache:     make(map[string]chroma.Lexer, 8),
		preHighlighted: preHighlighted,
	}

	mdRenderer := buildMarkdownRenderer(nr, opts)
	nr.selfRenderer = mdRenderer

	var blockBuf bytes.Buffer
	var idCounts = make(map[string]int)
	prevBodyEndLine := 1

	for child := doc.FirstChild(); child != nil; child = child.NextSibling() {
		startLine, endLine := resolveBlockLines(child, bodyBytes, bodyLineStarts, prevBodyEndLine)
		if endLine >= prevBodyEndLine {
			prevBodyEndLine = endLine + 1
		}
		absStart := startLine + lineOffset
		absEnd := endLine + lineOffset

		if h, ok := child.(*ast.Heading); ok {
			idAttr, _ := h.AttributeString("id")
			idBytes, _ := idAttr.([]byte)
			res.TOC = append(res.TOC, TOCItem{
				ID:        string(idBytes),
				Level:     h.Level,
				Text:      extractPlainText(h, bodyBytes),
				LineStart: absStart,
			})
		}

		blockBuf.Reset()
		nr.lastBlockTrustedCallout = false
		if err := mdRenderer.Render(&blockBuf, bodyBytes, child); err != nil {
			continue
		}
		rawBlockHTML := strings.TrimSpace(blockBuf.String())
		if rawBlockHTML == "" {
			continue
		}

		// Wrap tables and footnote lists to match Design 01 styling.
		if child.Kind() == east.KindTable {
			rawBlockHTML = `<div class="dr-table-wrap">` + rawBlockHTML + `</div>`
		} else if child.Kind() == east.KindFootnoteList {
			rawBlockHTML = `<aside class="dr-footnotes">` + rawBlockHTML + `</aside>`
		}

		if opts.RawHTML == "sanitized" && !nr.lastBlockTrustedCallout {
			rawBlockHTML = sanitizeBlockHTML(rawBlockHTML, opts, &res.Stats)
			rawBlockHTML = strings.TrimSpace(rawBlockHTML)
			if rawBlockHTML == "" {
				continue
			}
			for placeholder, replacement := range nr.blockedPlace {
				rawBlockHTML = strings.ReplaceAll(rawBlockHTML, placeholder, replacement)
			}
			clear(nr.blockedPlace)
		}

		blk := buildBlock(rawBlockHTML, absStart, absEnd, idCounts)
		res.Blocks = append(res.Blocks, blk)
	}

	res.Stats.Blocks = len(res.Blocks)

	// Group blocks into 30-block <section class="dr-chunk"> containers.
	var fullHTML strings.Builder
	fullHTML.Grow(len(normalized) * 2)
	var chunkBuf strings.Builder
	for i := 0; i < len(res.Blocks); i += chunkBlockCount {
		end := min(len(res.Blocks), i+chunkBlockCount)
		slice := res.Blocks[i:end]
		chunkIdx := i / chunkBlockCount
		cStart := slice[0].StartLine
		cEnd := slice[len(slice)-1].EndLine

		chunkBuf.Reset()
		chunkBuf.WriteString(`<section class="dr-chunk" data-chunk-index="`)
		chunkBuf.WriteString(strconv.Itoa(chunkIdx))
		chunkBuf.WriteString(`" data-line-start="`)
		chunkBuf.WriteString(strconv.Itoa(cStart))
		chunkBuf.WriteString(`" data-line-end="`)
		chunkBuf.WriteString(strconv.Itoa(cEnd))
		chunkBuf.WriteString(`">`)
		for _, b := range slice {
			chunkBuf.WriteByte('\n')
			chunkBuf.WriteString(b.HTML)
		}
		chunkBuf.WriteString("\n</section>")

		chunkHTML := chunkBuf.String()
		res.Chunks = append(res.Chunks, Chunk{
			Index:     chunkIdx,
			StartLine: cStart,
			EndLine:   cEnd,
			HTML:      chunkHTML,
			Blocks:    slice,
		})

		if fullHTML.Len() > 0 {
			fullHTML.WriteByte('\n')
		}
		fullHTML.WriteString(chunkHTML)
	}
	res.HTML = fullHTML.String()

	elapsedMs := float64(time.Since(startTime).Microseconds()) / 1000.0
	if elapsedMs < 0.1 {
		elapsedMs = 0.1
	}
	res.ParseMs = math.Round(elapsedMs*10) / 10
	return res
}

func buildMarkdownRenderer(nr *drNodeRenderer, opts Options) renderer.Renderer {
	htmlOpts := []ghtml.Option{ghtml.WithXHTML()}
	if opts.RawHTML == "sanitized" {
		htmlOpts = append(htmlOpts, ghtml.WithUnsafe())
	}

	return renderer.NewRenderer(
		renderer.WithNodeRenderers(
			util.Prioritized(nr, 50),
			util.Prioritized(extension.NewTableHTMLRenderer(), 500),
			util.Prioritized(extension.NewStrikethroughHTMLRenderer(), 500),
			util.Prioritized(extension.NewTaskCheckBoxHTMLRenderer(), 500),
			util.Prioritized(extension.NewFootnoteHTMLRenderer(), 500),
			util.Prioritized(ghtml.NewRenderer(htmlOpts...), 1000),
		),
	)
}

func buildBlock(canonicalHTML string, startLine, endLine int, idCounts map[string]int) Block {
	h := fnv.New64a()
	_, _ = h.Write([]byte(canonicalHTML))
	var sum [8]byte
	h.Sum(sum[:0])
	hashHex := hex.EncodeToString(sum[:])

	baseID := "b-" + hashHex[:12]
	blockID := baseID
	if idCounts != nil {
		count := idCounts[baseID]
		idCounts[baseID] = count + 1
		if count > 0 {
			blockID = baseID + "-" + strconv.Itoa(count)
		}
	}

	annotated := injectBlockAttrs(canonicalHTML, blockID, startLine, endLine)
	return Block{
		ID:        blockID,
		Hash:      hashHex,
		StartLine: startLine,
		EndLine:   endLine,
		HTML:      annotated,
	}
}

func injectBlockAttrs(htmlStr, blockID string, startLine, endLine int) string {
	var b strings.Builder
	b.Grow(len(htmlStr) + 64)

	writeAttrs := func() {
		b.WriteString(` data-block-id="`)
		b.WriteString(blockID)
		b.WriteString(`" data-line-start="`)
		b.WriteString(strconv.Itoa(startLine))
		b.WriteString(`" data-line-end="`)
		b.WriteString(strconv.Itoa(endLine))
		b.WriteByte('"')
	}

	if !strings.HasPrefix(htmlStr, "<") {
		b.WriteString(`<div class="dr-block"`)
		writeAttrs()
		b.WriteByte('>')
		b.WriteString(htmlStr)
		b.WriteString(`</div>`)
		return b.String()
	}
	gt := strings.IndexByte(htmlStr, '>')
	if gt <= 1 {
		b.WriteString(`<div class="dr-block"`)
		writeAttrs()
		b.WriteByte('>')
		b.WriteString(htmlStr)
		b.WriteString(`</div>`)
		return b.String()
	}
	// Self-closing tag like <hr />
	if htmlStr[gt-1] == '/' {
		b.WriteString(htmlStr[:gt-1])
		writeAttrs()
		b.WriteString(" /")
		b.WriteString(htmlStr[gt:])
		return b.String()
	}
	b.WriteString(htmlStr[:gt])
	writeAttrs()
	b.WriteString(htmlStr[gt:])
	return b.String()
}

func normalizeNewlines(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func computeLineStarts(s string) []int {
	starts := make([]int, 1, 64)
	starts[0] = 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' && i+1 <= len(s) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func computeLineStartsBytes(b []byte) []int {
	starts := make([]int, 1, 64)
	starts[0] = 0
	for i := 0; i < len(b); i++ {
		if b[i] == '\n' && i+1 <= len(b) {
			starts = append(starts, i+1)
		}
	}
	return starts
}

func lineForOffset(lineStarts []int, off int) int {
	if off <= 0 || len(lineStarts) == 0 {
		return 1
	}
	idx := sort.Search(len(lineStarts), func(i int) bool {
		return lineStarts[i] > off
	})
	if idx <= 0 {
		return 1
	}
	return idx
}

func countWords(s string) int {
	words := 0
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		isSpace := c == ' ' || c == '\t' || c == '\n' || c == '\r'
		if isSpace {
			inWord = false
		} else if !inWord {
			inWord = true
			words++
		}
	}
	return words
}

type fmEntry struct {
	Key   string
	Value string
}

func extractFrontmatter(normalized string, lineStarts []int) ([]fmEntry, int, int) {
	if len(lineStarts) < 3 {
		return nil, 0, 0
	}
	firstLineEnd := lineStarts[1] - 1
	if strings.TrimSpace(normalized[:firstLineEnd]) != "---" {
		return nil, 0, 0
	}

	maxScan := min(len(lineStarts), 500)
	closeLineIdx := -1
	for i := 1; i < maxScan; i++ {
		start := lineStarts[i]
		var end int
		if i+1 < len(lineStarts) {
			end = lineStarts[i+1] - 1
		} else {
			end = len(normalized)
		}
		trimmed := strings.TrimSpace(normalized[start:end])
		if trimmed == "---" || trimmed == "..." {
			closeLineIdx = i
			break
		}
	}
	if closeLineIdx < 0 {
		return nil, 0, 0
	}

	yamlText := normalized[lineStarts[1]:lineStarts[closeLineIdx]]
	if len(yamlText) > maxFrontmatterBytes {
		return nil, 0, 0
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(yamlText), &doc); err != nil {
		return nil, 0, 0
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, 0, 0
	}

	mapping := doc.Content[0]
	if len(mapping.Content)/2 > maxFrontmatterEntries {
		return nil, 0, 0
	}
	entries := make([]fmEntry, 0, len(mapping.Content)/2)
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		kNode := mapping.Content[i]
		vNode := mapping.Content[i+1]
		entries = append(entries, fmEntry{
			Key:   kNode.Value,
			Value: formatYAMLValue(vNode),
		})
	}

	endLineNum := closeLineIdx + 1 // 1-based line number of closing ---
	var bodyStart int
	if closeLineIdx+1 < len(lineStarts) {
		bodyStart = lineStarts[closeLineIdx+1]
	} else {
		bodyStart = len(normalized)
	}
	return entries, endLineNum, bodyStart
}

func formatYAMLValue(n *yaml.Node) string {
	return formatYAMLValueDepth(n, 0)
}

func formatYAMLValueDepth(n *yaml.Node, depth int) string {
	if depth > maxFrontmatterDepth {
		return ""
	}
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Value
	case yaml.SequenceNode:
		parts := make([]string, 0, len(n.Content))
		for _, item := range n.Content {
			parts = append(parts, formatYAMLValueDepth(item, depth+1))
		}
		return strings.Join(parts, ", ")
	case yaml.MappingNode:
		parts := make([]string, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			parts = append(parts, n.Content[i].Value+": "+formatYAMLValueDepth(n.Content[i+1], depth+1))
		}
		return strings.Join(parts, "; ")
	default:
		return ""
	}
}

func renderFrontmatterHTML(entries []fmEntry) string {
	var b strings.Builder
	b.WriteString(`<div class="dr-frontmatter"><div class="dr-fm-header">YAML FRONTMATTER</div><div class="dr-fm-grid">`)
	for _, e := range entries {
		b.WriteString(`<div class="dr-fm-row"><span class="dr-fm-key">`)
		b.WriteString(html.EscapeString(e.Key))
		b.WriteString(`</span><span class="dr-fm-val">`)
		b.WriteString(html.EscapeString(e.Value))
		b.WriteString(`</span></div>`)
	}
	b.WriteString(`</div></div>`)
	return b.String()
}

func resolveBlockLines(n ast.Node, source []byte, lineStarts []int, hintLine int) (int, int) {
	if mn, ok := n.(*MathBlockNode); ok {
		startLine := lineForOffset(lineStarts, mn.StartOff)
		endLine := lineForOffset(lineStarts, mn.EndOff)
		if endLine < startLine {
			endLine = startLine
		}
		return startLine, endLine
	}

	minOff, maxOff, found := nodeByteRange(n)
	if found {
		startLine := lineForOffset(lineStarts, minOff)
		endOff := maxOff
		if endOff > minOff {
			endOff--
		}
		endLine := lineForOffset(lineStarts, endOff)

		if n.Kind() == ast.KindFencedCodeBlock {
			if startLine > 1 {
				startLine--
			}
			if endLine < len(lineStarts) {
				nextLineStart := lineStarts[endLine]
				nextLineEnd := len(source)
				if endLine+1 < len(lineStarts) {
					nextLineEnd = lineStarts[endLine+1]
				}
				nextLine := bytes.TrimSpace(source[nextLineStart:nextLineEnd])
				if bytes.HasPrefix(nextLine, []byte("```")) || bytes.HasPrefix(nextLine, []byte("~~~")) {
					endLine++
				}
			}
		}
		return startLine, max(startLine, endLine)
	}

	// Fallback for ThematicBreak or empty FencedCodeBlock without segments
	for l := max(1, hintLine); l <= len(lineStarts); l++ {
		start := lineStarts[l-1]
		end := len(source)
		if l < len(lineStarts) {
			end = lineStarts[l]
		}
		trimmed := bytes.TrimSpace(source[start:end])
		if len(trimmed) == 0 {
			continue
		}
		if n.Kind() == ast.KindFencedCodeBlock {
			endL := l
			for ll := l + 1; ll <= len(lineStarts); ll++ {
				s2 := lineStarts[ll-1]
				e2 := len(source)
				if ll < len(lineStarts) {
					e2 = lineStarts[ll]
				}
				t2 := bytes.TrimSpace(source[s2:e2])
				if bytes.HasPrefix(t2, []byte("```")) || bytes.HasPrefix(t2, []byte("~~~")) {
					endL = ll
					break
				}
			}
			return l, endL
		}
		return l, l
	}

	return hintLine, hintLine
}

func nodeByteRange(n ast.Node) (int, int, bool) {
	minOff := int(^uint(0) >> 1)
	maxOff := -1
	found := false

	var inspect func(cur ast.Node)
	inspect = func(cur ast.Node) {
		if cur.Type() == ast.TypeBlock || cur.Kind() == ast.KindParagraph || cur.Kind() == ast.KindHeading {
			segs := cur.Lines()
			if segs != nil {
				for i := 0; i < segs.Len(); i++ {
					seg := segs.At(i)
					if seg.Start < minOff {
						minOff = seg.Start
					}
					if seg.Stop > maxOff {
						maxOff = seg.Stop
					}
					found = true
				}
			}
		}
		for c := cur.FirstChild(); c != nil; c = c.NextSibling() {
			inspect(c)
		}
	}
	inspect(n)
	return minOff, maxOff, found
}

func extractPlainText(n ast.Node, source []byte) string {
	var b strings.Builder
	var walk func(cur ast.Node)
	walk = func(cur ast.Node) {
		switch v := cur.(type) {
		case *ast.Text:
			b.Write(v.Segment.Value(source))
			if v.SoftLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(v.Value)
		case *MathInlineNode:
			b.WriteString(v.Tex)
		}
		for c := cur.FirstChild(); c != nil; c = c.NextSibling() {
			walk(c)
		}
	}
	walk(n)
	return strings.TrimSpace(b.String())
}

func makeNonce() string {
	var buf [8]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

type drNodeRenderer struct {
	opts                    Options
	stats                   *Stats
	nonce                   string
	blockedCounter          int
	blockedPlace            map[string]string
	lexerCache              map[string]chroma.Lexer
	preHighlighted          map[*ast.FencedCodeBlock]string
	selfRenderer            renderer.Renderer
	lastBlockTrustedCallout bool
}

type codeJob struct {
	node *ast.FencedCodeBlock
	lang string
	code string
}

func preHighlightCodeBlocks(doc ast.Node, source []byte) map[*ast.FencedCodeBlock]string {
	var jobs []codeJob
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		fcb, ok := n.(*ast.FencedCodeBlock)
		if !ok {
			return ast.WalkContinue, nil
		}
		lang := strings.TrimSpace(string(fcb.Language(source)))
		if lang == "" || strings.EqualFold(lang, "mermaid") {
			return ast.WalkSkipChildren, nil
		}
		var cb bytes.Buffer
		lines := fcb.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			cb.Write(seg.Value(source))
		}
		code := strings.TrimRight(cb.String(), "\n")
		if code != "" {
			jobs = append(jobs, codeJob{node: fcb, lang: lang, code: code})
		}
		return ast.WalkSkipChildren, nil
	})
	if len(jobs) < 4 {
		return nil
	}

	// Resolve lexers upfront so worker goroutines only read an immutable map.
	lexerMap := make(map[string]chroma.Lexer, 8)
	for _, j := range jobs {
		if _, seen := lexerMap[j.lang]; !seen {
			lexerMap[j.lang] = lexers.Get(j.lang)
		}
	}

	results := make([]string, len(jobs))
	workers := min(runtime.GOMAXPROCS(0), len(jobs))
	var nextIdx atomic.Int64
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func() {
			defer wg.Done()
			var buf bytes.Buffer
			for {
				idx := int(nextIdx.Add(1) - 1)
				if idx >= len(jobs) {
					return
				}
				j := jobs[idx]
				buf.Reset()
				buf.Grow(len(j.code) * 2)
				buf.WriteString(`<div class="dr-code-wrap"><div class="dr-code-head"><span class="dr-code-lang">`)
				writeEscapedString(&buf, j.lang)
				buf.WriteString(`</span></div><pre class="dr-code"><code>`)
				highlightCode(&buf, j.code, j.lang, lexerMap)
				buf.WriteString(`</code></pre></div>`)
				results[idx] = buf.String()
			}
		}()
	}
	wg.Wait()

	out := make(map[*ast.FencedCodeBlock]string, len(jobs))
	for i, j := range jobs {
		out[j.node] = results[i]
	}
	return out
}

func (r *drNodeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, r.renderFencedCodeBlock)
	reg.Register(ast.KindCodeBlock, r.renderCodeBlock)
	reg.Register(ast.KindBlockquote, r.renderBlockquote)
	reg.Register(ast.KindHTMLBlock, r.renderHTMLBlock)
	reg.Register(ast.KindRawHTML, r.renderRawHTML)
	reg.Register(ast.KindImage, r.renderImage)
	reg.Register(ast.KindLink, r.renderLink)
	reg.Register(ast.KindAutoLink, r.renderAutoLink)
	reg.Register(KindMathBlock, r.renderMathBlock)
	reg.Register(KindMathInline, r.renderMathInline)
}

func (r *drNodeRenderer) renderFencedCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)
	if r.preHighlighted != nil {
		if pre, ok := r.preHighlighted[n]; ok {
			_, _ = w.WriteString(pre)
			return ast.WalkSkipChildren, nil
		}
	}
	lang := strings.TrimSpace(string(n.Language(source)))

	var codeBuf bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		codeBuf.Write(seg.Value(source))
	}
	code := strings.TrimRight(codeBuf.String(), "\n")

	if strings.EqualFold(lang, "mermaid") {
		r.stats.HasMermaid = true
		if r.opts.Mermaid {
			_, _ = w.WriteString(`<div class="dr-mermaid-pending" data-mermaid="`)
			_, _ = w.WriteString(html.EscapeString(code))
			_, _ = w.WriteString(`"><pre class="dr-code"><code>`)
			_, _ = w.WriteString(html.EscapeString(code))
			_, _ = w.WriteString(`</code></pre></div>`)
			return ast.WalkSkipChildren, nil
		}
	}

	_, _ = w.WriteString(`<div class="dr-code-wrap">`)
	if lang != "" {
		_, _ = w.WriteString(`<div class="dr-code-head"><span class="dr-code-lang">`)
		_, _ = w.WriteString(html.EscapeString(lang))
		_, _ = w.WriteString(`</span></div>`)
	}
	_, _ = w.WriteString(`<pre class="dr-code"><code>`)
	highlightCode(w, code, lang, r.lexerCache)
	_, _ = w.WriteString(`</code></pre></div>`)

	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.CodeBlock)
	var codeBuf bytes.Buffer
	lines := n.Lines()
	for i := 0; i < lines.Len(); i++ {
		seg := lines.At(i)
		codeBuf.Write(seg.Value(source))
	}
	code := strings.TrimRight(codeBuf.String(), "\n")
	_, _ = w.WriteString(`<div class="dr-code-wrap"><pre class="dr-code"><code>`)
	_, _ = w.WriteString(html.EscapeString(code))
	_, _ = w.WriteString(`</code></pre></div>`)
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderBlockquote(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if r.opts.Callouts && entering {
		if calloutType, handled := r.tryRenderCallout(w, source, node); handled {
			_ = calloutType
			return ast.WalkSkipChildren, nil
		}
	}
	if entering {
		_, _ = w.WriteString("<blockquote>\n")
	} else {
		_, _ = w.WriteString("</blockquote>\n")
	}
	return ast.WalkContinue, nil
}

func (r *drNodeRenderer) tryRenderCallout(w util.BufWriter, source []byte, bq ast.Node) (string, bool) {
	firstPara, ok := bq.FirstChild().(*ast.Paragraph)
	if !ok {
		return "", false
	}

	// Goldmark's link parser can split `[` into its own *ast.Text node before `!NOTE]`.
	// Gather consecutive *ast.Text nodes belonging to the first line of the paragraph.
	var firstLineNodes []*ast.Text
	var firstLineBuf strings.Builder
	for cur := firstPara.FirstChild(); cur != nil; cur = cur.NextSibling() {
		tn, isText := cur.(*ast.Text)
		if !isText {
			break
		}
		firstLineNodes = append(firstLineNodes, tn)
		firstLineBuf.Write(tn.Segment.Value(source))
		if tn.SoftLineBreak() || tn.HardLineBreak() {
			break
		}
	}
	if len(firstLineNodes) == 0 {
		return "", false
	}

	rawFirst := strings.TrimSpace(firstLineBuf.String())
	m := reCalloutPrefix.FindStringSubmatch(rawFirst)
	if m == nil {
		return "", false
	}

	cType := strings.ToLower(m[1])
	remainder := strings.TrimSpace(m[2])

	// Save segments so AST remains clean after rendering.
	type savedSeg struct {
		node *ast.Text
		seg  text.Segment
		soft bool
		hard bool
	}
	saved := make([]savedSeg, len(firstLineNodes))
	for i, tn := range firstLineNodes {
		saved[i] = savedSeg{
			node: tn,
			seg:  tn.Segment,
			soft: tn.SoftLineBreak(),
			hard: tn.HardLineBreak(),
		}
	}

	// Consume `[!TYPE]` (and trailing space if remainder exists) across firstLineNodes.
	prefixByteLen := strings.Index(firstLineBuf.String(), "]") + 1
	fullStr := firstLineBuf.String()
	for prefixByteLen < len(fullStr) && (fullStr[prefixByteLen] == ' ' || fullStr[prefixByteLen] == '\t') {
		prefixByteLen++
	}
	toDrop := prefixByteLen
	for _, tn := range firstLineNodes {
		segLen := tn.Segment.Len()
		if toDrop >= segLen {
			toDrop -= segLen
			tn.Segment = text.NewSegment(tn.Segment.Stop, tn.Segment.Stop)
			if remainder == "" {
				tn.SetSoftLineBreak(false)
				tn.SetHardLineBreak(false)
			}
		} else if toDrop > 0 {
			tn.Segment = text.NewSegment(tn.Segment.Start+toDrop, tn.Segment.Stop)
			toDrop = 0
		}
	}

	skipFirstPara := remainder == "" && firstLineNodes[len(firstLineNodes)-1].NextSibling() == nil

	var bodyBuf bytes.Buffer
	for c := bq.FirstChild(); c != nil; c = c.NextSibling() {
		if c == firstPara && skipFirstPara {
			continue
		}
		_ = r.selfRenderer.Render(&bodyBuf, source, c)
	}

	for _, s := range saved {
		s.node.Segment = s.seg
		s.node.SetSoftLineBreak(s.soft)
		s.node.SetHardLineBreak(s.hard)
	}

	bodyHTML := bodyBuf.String()
	if r.opts.RawHTML == "sanitized" {
		bodyHTML = sanitizeBlockHTML(bodyHTML, r.opts, r.stats)
		for placeholder, replacement := range r.blockedPlace {
			bodyHTML = strings.ReplaceAll(bodyHTML, placeholder, replacement)
		}
		clear(r.blockedPlace)
		r.lastBlockTrustedCallout = true
	}

	_, _ = w.WriteString(`<div class="dr-callout dr-callout-`)
	_, _ = w.WriteString(cType)
	_, _ = w.WriteString(`"><div class="dr-callout-title">`)
	_, _ = w.WriteString(calloutIcons[cType])
	_, _ = w.WriteString(`<span>`)
	_, _ = w.WriteString(strings.ToUpper(cType))
	_, _ = w.WriteString(`</span></div><div class="dr-callout-body">`)
	_, _ = w.WriteString(bodyHTML)
	_, _ = w.WriteString(`</div></div>`)
	return cType, true
}

func (r *drNodeRenderer) renderHTMLBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.HTMLBlock)
	var buf bytes.Buffer
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		buf.Write(seg.Value(source))
	}
	if n.HasClosure() {
		buf.Write(n.ClosureLine.Value(source))
	}
	raw := buf.String()

	if r.opts.RawHTML == "sanitized" {
		_, _ = w.WriteString(raw)
		return ast.WalkSkipChildren, nil
	}

	_, _ = w.WriteString(`<div class="dr-escaped-html"><span class="dr-escaped-tag">RAW HTML ESCAPED</span><code>`)
	_, _ = w.WriteString(html.EscapeString(strings.TrimRight(raw, "\r\n")))
	_, _ = w.WriteString(`</code></div>`)
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderRawHTML(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.RawHTML)
	var buf bytes.Buffer
	for i := 0; i < n.Segments.Len(); i++ {
		seg := n.Segments.At(i)
		buf.Write(seg.Value(source))
	}
	raw := buf.String()

	if r.opts.RawHTML == "sanitized" {
		_, _ = w.WriteString(raw)
		return ast.WalkSkipChildren, nil
	}

	_, _ = w.WriteString(html.EscapeString(raw))
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderImage(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.Image)
	alt := extractPlainText(n, source)
	rawSrc := string(n.Destination)
	cleaned, isRemote, isSafe := classifyURL(rawSrc, true)

	if !isSafe {
		r.writeBlockedPlaceholder(w, rawSrc)
		return ast.WalkSkipChildren, nil
	}

	if isRemote {
		if !r.opts.RemoteImages {
			r.stats.RemoteImagesBlocked++
			r.writeBlockedPlaceholder(w, cleaned)
			return ast.WalkSkipChildren, nil
		}
		_, _ = w.WriteString(`<img class="dr-remote-img" src="`)
		_, _ = w.WriteString(html.EscapeString(cleaned))
		_, _ = w.WriteString(`" alt="`)
		_, _ = w.WriteString(html.EscapeString(alt))
		_, _ = w.WriteString(`" />`)
		return ast.WalkSkipChildren, nil
	}

	finalSrc := cleaned
	if !strings.HasPrefix(strings.ToLower(cleaned), "data:") {
		rewritten, ok := rewriteLocalImageAssetURL(r.opts.DocID, cleaned)
		if !ok {
			r.writeBlockedPlaceholder(w, rawSrc)
			return ast.WalkSkipChildren, nil
		}
		finalSrc = rewritten
	}
	_, _ = w.WriteString(`<img class="dr-local-img" src="`)
	_, _ = w.WriteString(html.EscapeString(finalSrc))
	_, _ = w.WriteString(`" alt="`)
	_, _ = w.WriteString(html.EscapeString(alt))
	_, _ = w.WriteString(`" />`)
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) writeBlockedPlaceholder(w util.BufWriter, src string) {
	rendered := renderBlockedImageHTML(src)
	if r.opts.RawHTML == "sanitized" {
		r.blockedCounter++
		token := "@@DR_BLOCKED_" + r.nonce + "_" + strconv.Itoa(r.blockedCounter) + "@@"
		r.blockedPlace[token] = rendered
		_, _ = w.WriteString(token)
		return
	}
	_, _ = w.WriteString(rendered)
}

func (r *drNodeRenderer) renderLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		n := node.(*ast.Link)
		cleaned, _, isSafe := classifyURL(string(n.Destination), false)
		if !isSafe {
			cleaned = "#blocked-unsafe-scheme"
		}
		_, _ = w.WriteString(`<a class="dr-link" href="`)
		_, _ = w.WriteString(html.EscapeString(cleaned))
		_, _ = w.WriteString(`"`)
		if len(n.Title) > 0 {
			_, _ = w.WriteString(` title="`)
			_, _ = w.WriteString(html.EscapeString(string(n.Title)))
			_, _ = w.WriteString(`"`)
		}
		_, _ = w.WriteString(`>`)
	} else {
		_, _ = w.WriteString(`</a>`)
	}
	return ast.WalkContinue, nil
}

func (r *drNodeRenderer) renderAutoLink(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.AutoLink)
	rawURL := string(n.URL(source))
	label := string(n.Label(source))
	cleaned, _, isSafe := classifyURL(rawURL, false)
	if !isSafe {
		cleaned = "#blocked-unsafe-scheme"
	}
	_, _ = w.WriteString(`<a class="dr-link" href="`)
	_, _ = w.WriteString(html.EscapeString(cleaned))
	_, _ = w.WriteString(`">`)
	_, _ = w.WriteString(html.EscapeString(label))
	_, _ = w.WriteString(`</a>`)
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderMathBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*MathBlockNode)
	r.stats.HasMath = true

	var buf bytes.Buffer
	if n.InlineTex != "" {
		buf.WriteString(n.InlineTex)
	}
	for i := 0; i < n.Lines().Len(); i++ {
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		seg := n.Lines().At(i)
		buf.Write(bytes.TrimRight(seg.Value(source), "\r\n"))
	}
	tex := strings.TrimSpace(buf.String())

	if !r.opts.Math {
		_, _ = w.WriteString(`<pre class="dr-code"><code>$$`)
		_, _ = w.WriteString(html.EscapeString(tex))
		_, _ = w.WriteString(`$$</code></pre>`)
		return ast.WalkSkipChildren, nil
	}

	esc := html.EscapeString(tex)
	_, _ = w.WriteString(`<div class="dr-math-block" data-tex="`)
	_, _ = w.WriteString(esc)
	_, _ = w.WriteString(`">`)
	_, _ = w.WriteString(esc)
	_, _ = w.WriteString(`</div>`)
	return ast.WalkSkipChildren, nil
}

func (r *drNodeRenderer) renderMathInline(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*MathInlineNode)
	r.stats.HasMath = true
	esc := html.EscapeString(n.Tex)
	if !r.opts.Math {
		_, _ = w.WriteString(`$`)
		_, _ = w.WriteString(esc)
		_, _ = w.WriteString(`$`)
		return ast.WalkSkipChildren, nil
	}
	_, _ = w.WriteString(`<span class="dr-math-inline" data-tex="`)
	_, _ = w.WriteString(esc)
	_, _ = w.WriteString(`">`)
	_, _ = w.WriteString(esc)
	_, _ = w.WriteString(`</span>`)
	return ast.WalkSkipChildren, nil
}
