package markdown

import (
	"io"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

func tokenClassForType(tt chroma.TokenType) string {
	switch tt {
	case chroma.Keyword,
		chroma.KeywordConstant,
		chroma.KeywordDeclaration,
		chroma.KeywordNamespace,
		chroma.KeywordPseudo,
		chroma.KeywordReserved,
		chroma.OperatorWord,
		chroma.GenericHeading,
		chroma.GenericSubheading:
		return "tok-kw"
	case chroma.KeywordType,
		chroma.NameClass,
		chroma.NameBuiltin,
		chroma.NameBuiltinPseudo,
		chroma.NameNamespace,
		chroma.NameTag,
		chroma.NameEntity,
		chroma.NameException,
		chroma.NameDecorator:
		return "tok-type"
	case chroma.GenericInserted:
		return "tok-add"
	case chroma.GenericDeleted:
		return "tok-del"
	}

	switch tt.SubCategory() {
	case chroma.LiteralString:
		return "tok-str"
	case chroma.LiteralNumber:
		return "tok-num"
	}

	switch tt.Category() {
	case chroma.Keyword:
		return "tok-kw"
	case chroma.LiteralString:
		return "tok-str"
	case chroma.LiteralNumber:
		return "tok-num"
	case chroma.Comment:
		return "tok-cm"
	}
	return ""
}

// highlightCode writes Chroma-highlighted HTML using Downright's semantic .tok-* classes.
func highlightCode(w io.StringWriter, code, lang string, lexerCache map[string]chroma.Lexer) {
	if code == "" {
		return
	}
	lang = strings.TrimSpace(lang)
	if lang == "" {
		writeEscapedString(w, code)
		return
	}

	var lexer chroma.Lexer
	if lexerCache != nil {
		var ok bool
		lexer, ok = lexerCache[lang]
		if !ok {
			lexer = lexers.Get(lang)
			lexerCache[lang] = lexer
		}
	} else {
		lexer = lexers.Get(lang)
	}
	if lexer == nil {
		writeEscapedString(w, code)
		return
	}

	iter, err := lexer.Tokenise(nil, code)
	if err != nil {
		writeEscapedString(w, code)
		return
	}

	var openClass string
	for tok := iter(); tok != chroma.EOF; tok = iter() {
		if tok.Value == "" {
			continue
		}
		cls := tokenClassForType(tok.Type)
		if cls != openClass {
			if openClass != "" {
				_, _ = w.WriteString("</span>")
			}
			if cls != "" {
				_, _ = w.WriteString(`<span class="`)
				_, _ = w.WriteString(cls)
				_, _ = w.WriteString(`">`)
			}
			openClass = cls
		}
		writeEscapedString(w, tok.Value)
	}
	if openClass != "" {
		_, _ = w.WriteString("</span>")
	}
}

func writeEscapedString(w io.StringWriter, s string) {
	last := 0
	for i := 0; i < len(s); i++ {
		var esc string
		switch s[i] {
		case '&':
			esc = "&amp;"
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '"':
			esc = "&#34;"
		case '\'':
			esc = "&#39;"
		default:
			continue
		}
		if i > last {
			_, _ = w.WriteString(s[last:i])
		}
		_, _ = w.WriteString(esc)
		last = i + 1
	}
	if last < len(s) {
		_, _ = w.WriteString(s[last:])
	}
}
