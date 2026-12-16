package markdown

import (
	"bytes"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const blockedImageSVG = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><line x1="4" y1="4" x2="20" y2="20"/></svg>`

var sanitizedHTMLPolicy = buildSanitizedPolicy()

func buildSanitizedPolicy() *bluemonday.Policy {
	p := bluemonday.NewPolicy()

	p.AllowElements(
		"details", "summary", "kbd", "sub", "sup", "mark", "abbr", "ins", "del",
		"br", "hr", "p", "h1", "h2", "h3", "h4", "h5", "h6",
		"ul", "ol", "li", "input",
		"table", "thead", "tbody", "tr", "th", "td",
		"pre", "code", "span", "div", "blockquote",
		"a", "img", "section", "aside", "figure", "figcaption",
		"strong", "em", "s",
	)

	// Safe URLs on links and images
	p.AllowURLSchemes("http", "https", "mailto")
	p.AllowRelativeURLs(true)
	p.AllowDataURIImages()
	p.AllowAttrs("href", "title", "rel").OnElements("a")
	p.AllowAttrs("src", "alt", "title", "width", "height").OnElements("img")

	// Safe interactive/semantic attributes
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled", "aria-label").OnElements("input")
	p.AllowAttrs("open").OnElements("details")
	p.AllowAttrs("title").OnElements("abbr")
	p.AllowAttrs("start", "type").OnElements("ol")
	p.AllowAttrs("colspan", "rowspan", "align").OnElements("th", "td")
	p.AllowStyles("text-align").Matching(regexp.MustCompile(`^(left|center|right|justify)$`)).OnElements("th", "td")

	// Presentation & Downright structural attributes (no arbitrary data-* on user tags except our math/mermaid attrs)
	p.AllowAttrs("class", "id").Globally()
	p.AllowAttrs("data-tex").OnElements("span", "div")
	p.AllowAttrs("data-mermaid").OnElements("div")
	p.AllowAttrs("role", "aria-label", "aria-hidden").OnElements("div", "span", "aside", "section", "figure")

	return p
}

func renderBlockedImageHTML(src string) string {
	return `<span class="dr-blocked-img">` +
		blockedImageSVG +
		`<span><strong>Remote image blocked:</strong> <code>` + html.EscapeString(src) + `</code></span></span>`
}

// cleanURLControlChars strips ASCII control chars and whitespace so obfuscated schemes
// like "java\tscript:..." are caught reliably.
func cleanURLControlChars(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range strings.TrimSpace(raw) {
		if r <= 0x1F || r == 0x7F {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func classifyURL(raw string, forImage bool) (cleaned string, isRemote bool, isSafe bool) {
	cleaned = cleanURLControlChars(raw)
	if cleaned == "" {
		return "#", false, !forImage
	}
	if strings.HasPrefix(cleaned, "#") {
		return cleaned, false, !forImage
	}
	if strings.HasPrefix(cleaned, "//") {
		return cleaned, true, true
	}

	// Detect scheme before '/', '?', '#'
	if colon := strings.IndexByte(cleaned, ':'); colon > 0 {
		prefix := cleaned[:colon]
		if !strings.ContainsAny(prefix, "/?#") {
			scheme := strings.ToLower(prefix)
			switch scheme {
			case "http", "https":
				return cleaned, true, true
			case "mailto":
				return cleaned, false, !forImage
			case "data":
				if forImage && isSafeDataImage(cleaned) {
					return cleaned, false, true
				}
				return "", false, false
			default:
				return "", false, false
			}
		}
	}

	return cleaned, false, true
}

func isSafeDataImage(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "data:image/png;") ||
		strings.HasPrefix(lower, "data:image/jpeg;") ||
		strings.HasPrefix(lower, "data:image/jpg;") ||
		strings.HasPrefix(lower, "data:image/gif;") ||
		strings.HasPrefix(lower, "data:image/webp;") ||
		strings.HasPrefix(lower, "data:image/avif;")
}

func rewriteLocalAssetURL(docID, relPath string) string {
	return "/__downright_asset__?doc=" + url.QueryEscape(docID) + "&path=" + url.QueryEscape(relPath)
}

// sanitizeBlockHTML runs bluemonday on rendered block HTML and enforces remote image blocking
// and local asset rewriting on any surviving raw <img> tags.
func sanitizeBlockHTML(blockHTML string, opts Options, stats *Stats) string {
	clean := sanitizedHTMLPolicy.Sanitize(blockHTML)
	if !strings.Contains(strings.ToLower(clean), "<img") {
		return clean
	}
	return postProcessSanitizedImages(clean, opts, stats)
}

func postProcessSanitizedImages(fragment string, opts Options, stats *Stats) string {
	ctxNode := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	nodes, err := xhtml.ParseFragment(strings.NewReader(fragment), ctxNode)
	if err != nil {
		return html.EscapeString(fragment)
	}

	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		for c := n.FirstChild; c != nil; {
			next := c.NextSibling
			if c.Type == xhtml.ElementNode && c.Data == "img" {
				var src string
				srcIdx := -1
				for i, attr := range c.Attr {
					if attr.Key == "src" {
						src = attr.Val
						srcIdx = i
						break
					}
				}
				cleaned, isRemote, isSafe := classifyURL(src, true)
				if !isSafe {
					n.RemoveChild(c)
					c = next
					continue
				}
				if isRemote && !opts.RemoteImages {
					stats.RemoteImagesBlocked++
					placeholderNodes, perr := xhtml.ParseFragment(strings.NewReader(renderBlockedImageHTML(cleaned)), ctxNode)
					if perr == nil && len(placeholderNodes) > 0 {
						for _, pn := range placeholderNodes {
							n.InsertBefore(pn, c)
						}
					}
					n.RemoveChild(c)
					c = next
					continue
				}
				if !isRemote && !strings.HasPrefix(strings.ToLower(cleaned), "data:") && !strings.HasPrefix(cleaned, "/__downright_asset__?") {
					if srcIdx >= 0 {
						c.Attr[srcIdx].Val = rewriteLocalAssetURL(opts.DocID, cleaned)
					}
				}
			} else {
				walk(c)
			}
			c = next
		}
	}

	root := &xhtml.Node{Type: xhtml.ElementNode, DataAtom: atom.Div, Data: "div"}
	for _, n := range nodes {
		root.AppendChild(n)
	}
	walk(root)

	var out bytes.Buffer
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		if err := xhtml.Render(&out, c); err != nil {
			return html.EscapeString(fragment)
		}
	}
	return out.String()
}
