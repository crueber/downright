package markdown

import (
	"bytes"
	"unicode"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

var (
	_ parser.BlockParser  = (*mathBlockParser)(nil)
	_ parser.InlineParser = (*mathInlineParser)(nil)
)

// KindMathBlock is the AST NodeKind for display math blocks ($$...$$).
var KindMathBlock = ast.NewNodeKind("DrMathBlock")

// KindMathInline is the AST NodeKind for inline math spans ($...$).
var KindMathInline = ast.NewNodeKind("DrMathInline")

// MathBlockNode represents a $$...$$ display math block.
type MathBlockNode struct {
	ast.BaseBlock
	InlineTex  string
	SingleLine bool
	StartOff   int
	EndOff     int
}

// Kind implements ast.Node.
func (n *MathBlockNode) Kind() ast.NodeKind { return KindMathBlock }

// Dump implements ast.Node.
func (n *MathBlockNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

// MathInlineNode represents a $...$ inline math span.
type MathInlineNode struct {
	ast.BaseInline
	Tex string
}

// Kind implements ast.Node.
func (n *MathInlineNode) Kind() ast.NodeKind { return KindMathInline }

// Dump implements ast.Node.
func (n *MathInlineNode) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, nil, nil)
}

type mathBlockParser struct{}

func (p *mathBlockParser) Trigger() []byte {
	return []byte{'$'}
}

func (p *mathBlockParser) Open(parent ast.Node, reader text.Reader, pc parser.Context) (ast.Node, parser.State) {
	line, seg := reader.PeekLine()
	trimmed := bytes.TrimSpace(line)
	if !bytes.HasPrefix(trimmed, []byte("$$")) {
		return nil, parser.NoChildren
	}

	// Single-line $$ expr $$
	rest := trimmed[2:]
	if len(rest) >= 2 && bytes.HasSuffix(rest, []byte("$$")) {
		inner := bytes.TrimSpace(rest[:len(rest)-2])
		node := &MathBlockNode{
			InlineTex:  string(inner),
			SingleLine: true,
			StartOff:   seg.Start,
			EndOff:     seg.Stop,
		}
		reader.AdvanceToEOL()
		return node, parser.NoChildren
	}

	// Multi-line $$ ... $$
	node := &MathBlockNode{
		InlineTex: string(bytes.TrimSpace(rest)),
		StartOff:  seg.Start,
		EndOff:    seg.Stop,
	}
	reader.AdvanceToEOL()
	return node, parser.NoChildren
}

func (p *mathBlockParser) Continue(node ast.Node, reader text.Reader, pc parser.Context) parser.State {
	mn := node.(*MathBlockNode)
	if mn.SingleLine {
		return parser.Close
	}
	line, seg := reader.PeekLine()
	trimmed := bytes.TrimSpace(line)
	if bytes.HasPrefix(trimmed, []byte("$$")) {
		mn.EndOff = seg.Stop
		reader.AdvanceToEOL()
		return parser.Close
	}
	if bytes.HasSuffix(trimmed, []byte("$$")) && len(trimmed) >= 2 {
		before := bytes.TrimSpace(trimmed[:len(trimmed)-2])
		if len(before) > 0 {
			mn.Lines().Append(text.NewSegment(seg.Start, seg.Start+len(before)))
		}
		mn.EndOff = seg.Stop
		reader.AdvanceToEOL()
		return parser.Close
	}
	mn.Lines().Append(seg)
	mn.EndOff = seg.Stop
	reader.AdvanceToEOL()
	return parser.Continue | parser.NoChildren
}

func (p *mathBlockParser) Close(node ast.Node, reader text.Reader, pc parser.Context) {}

func (p *mathBlockParser) CanInterruptParagraph() bool {
	return true
}

func (p *mathBlockParser) CanAcceptIndentedLine() bool {
	return false
}

type mathInlineParser struct{}

func (p *mathInlineParser) Trigger() []byte {
	return []byte{'$'}
}

func (p *mathInlineParser) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	if len(line) < 3 || line[0] != '$' || line[1] == '$' {
		return nil
	}
	if unicode.IsSpace(rune(line[1])) {
		return nil
	}

	// Scan to newline or closing unescaped $
	end := -1
	for i := 1; i < len(line); i++ {
		if line[i] == '\n' || line[i] == '\r' {
			break
		}
		if line[i] == '\\' {
			i++
			continue
		}
		if line[i] == '$' {
			if i+1 < len(line) && line[i+1] == '$' {
				return nil
			}
			if unicode.IsSpace(rune(line[i-1])) {
				continue
			}
			if i+1 < len(line) && line[i+1] >= '0' && line[i+1] <= '9' {
				continue
			}
			end = i
			break
		}
	}
	if end <= 1 {
		return nil
	}

	tex := string(line[1:end])
	block.Advance(end + 1)
	return &MathInlineNode{Tex: tex}
}
