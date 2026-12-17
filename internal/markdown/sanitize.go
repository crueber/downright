package markdown

import (
	"bytes"
	"errors"
	"fmt"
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

	// Safe URLs on links and images. Data URIs are accepted only for safe raster
	// image URLs on <img> (never SVG and never on <a href>); post-processing below
	// enforces the same policy again on parsed fragments.
	p.RequireParseableURLs(true)
	p.AllowURLSchemes("http", "https")
	p.AllowRelativeURLs(true)
	p.AllowURLSchemeWithCustomPolicy("mailto", func(u *url.URL) bool {
		return ValidateMailtoURL(u) == nil
	})
	p.AllowURLSchemeWithCustomPolicy("data", isSafeDataImageParsedURL)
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
				if forImage {
					return "", false, false
				}
				for _, r := range strings.TrimSpace(raw) {
					if r <= 0x20 || r == 0x7f {
						return "", false, false
					}
				}
				u, err := url.Parse(cleaned)
				if err != nil || ValidateMailtoURL(u) != nil {
					return "", false, false
				}
				return cleaned, false, true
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

func hasDisallowedMailtoControlChars(s string, allowBodyWhitespace bool) bool {
	for _, r := range s {
		if allowBodyWhitespace && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// ValidateMailtoURL enforces structural and header-injection safety for mailto: links
// shared across Markdown rendering, HTML sanitization, and external link opening.
func ValidateMailtoURL(u *url.URL) error {
	if u == nil || !strings.EqualFold(u.Scheme, "mailto") || u.Host != "" || u.User != nil {
		return errors.New("invalid mailto URL")
	}
	if hasDisallowedMailtoControlChars(u.Fragment, false) {
		return errors.New("mailto URL fragment contains control characters")
	}
	if rawFrag, err := url.PathUnescape(u.Fragment); err != nil || hasDisallowedMailtoControlChars(rawFrag, false) {
		return errors.New("mailto URL fragment contains control characters")
	}
	if u.Opaque == "" && u.RawQuery == "" {
		return errors.New("empty mailto URL")
	}
	if u.Opaque != "" {
		recipients, err := url.PathUnescape(u.Opaque)
		if err != nil {
			return fmt.Errorf("invalid mailto recipient: %w", err)
		}
		for _, r := range recipients {
			if r <= 0x20 || r == 0x7f || r == '<' || r == '>' {
				return errors.New("invalid mailto recipient")
			}
		}
		for _, rcpt := range strings.Split(recipients, ",") {
			at := strings.IndexByte(rcpt, '@')
			if rcpt == "" || at <= 0 || at == len(rcpt)-1 || strings.Count(rcpt, "@") != 1 {
				return errors.New("invalid mailto recipient")
			}
		}
	}
	if u.RawQuery != "" {
		for _, part := range strings.Split(u.RawQuery, "&") {
			if part == "" {
				continue
			}
			rawKey, rawVal, _ := strings.Cut(part, "=")
			key, err := url.QueryUnescape(rawKey)
			if err != nil {
				return fmt.Errorf("invalid mailto query key: %w", err)
			}
			keyTrim := strings.TrimSpace(key)
			if keyTrim == "" || hasDisallowedMailtoControlChars(key, false) {
				return errors.New("invalid mailto query key")
			}
			if strings.EqualFold(keyTrim, "attach") || strings.EqualFold(keyTrim, "attachment") {
				return errors.New("disallowed mailto attachment parameter")
			}
			val, err := url.QueryUnescape(rawVal)
			if err != nil {
				return fmt.Errorf("invalid mailto query value: %w", err)
			}
			if hasDisallowedMailtoControlChars(val, strings.EqualFold(keyTrim, "body")) {
				return errors.New("mailto URL query contains control characters")
			}
		}
	}
	return nil
}

// isSafeDataImageParsedURL applies the raster-only data URI policy to bluemonday's
// parsed URL form. SVG data URIs are intentionally excluded everywhere.
func isSafeDataImageParsedURL(u *url.URL) bool {
	if u == nil || !strings.EqualFold(u.Scheme, "data") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	lower := strings.ToLower(u.Opaque)
	for _, prefix := range []string{
		"image/png;base64,",
		"image/jpeg;base64,",
		"image/jpg;base64,",
		"image/gif;base64,",
		"image/webp;base64,",
		"image/avif;base64,",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

const localAssetPath = "/__downright_asset__"

func rewriteLocalAssetURL(docID, relPath string) string {
	return localAssetPath + "?doc=" + url.QueryEscape(docID) + "&path=" + url.QueryEscape(relPath)
}

// rewriteLocalImageAssetURL always binds a local image path to docID. Pre-existing
// /__downright_asset__ URLs (for example from raw HTML) are parsed and re-bound to
// docID so markup cannot reference another open document's asset namespace.
func rewriteLocalImageAssetURL(docID, raw string) (string, bool) {
	if strings.HasPrefix(raw, localAssetPath) {
		u, err := url.Parse(raw)
		if err != nil || u.Path != localAssetPath {
			return "", false
		}
		relPath := u.Query().Get("path")
		if relPath == "" {
			return "", false
		}
		return rewriteLocalAssetURL(docID, relPath), true
	}
	return rewriteLocalAssetURL(docID, raw), true
}

// sanitizeBlockHTML runs bluemonday on rendered block HTML and enforces remote image blocking,
// link data-URL rejection, and local asset rewriting on surviving raw <img>/<a> tags.
func sanitizeBlockHTML(blockHTML string, opts Options, stats *Stats) string {
	clean := sanitizedHTMLPolicy.Sanitize(blockHTML)
	lower := strings.ToLower(clean)
	if !strings.Contains(lower, "<img") && !strings.Contains(lower, "<a") {
		return clean
	}
	return postProcessSanitizedHTML(clean, opts, stats)
}

func stripUnsafeAnchorAttrs(anchor *xhtml.Node) {
	for i := 0; i < len(anchor.Attr); {
		attr := &anchor.Attr[i]
		if attr.Key != "href" {
			i++
			continue
		}
		cleaned := cleanURLControlChars(attr.Val)
		if strings.HasPrefix(strings.ToLower(cleaned), "data:") {
			anchor.Attr = append(anchor.Attr[:i], anchor.Attr[i+1:]...)
			continue
		}
		if _, _, safe := classifyURL(attr.Val, false); !safe {
			anchor.Attr = append(anchor.Attr[:i], anchor.Attr[i+1:]...)
			continue
		}
		i++
	}
}

func postProcessSanitizedHTML(fragment string, opts Options, stats *Stats) string {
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
				if !isRemote && !strings.HasPrefix(strings.ToLower(cleaned), "data:") {
					rewritten, ok := rewriteLocalImageAssetURL(opts.DocID, cleaned)
					if !ok {
						n.RemoveChild(c)
						c = next
						continue
					}
					if srcIdx >= 0 {
						c.Attr[srcIdx].Val = rewritten
					}
				}
			} else if c.Type == xhtml.ElementNode && c.Data == "a" {
				stripUnsafeAnchorAttrs(c)
				walk(c)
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
