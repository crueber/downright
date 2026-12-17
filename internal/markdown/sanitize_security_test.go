package markdown

import (
	"html"
	"net/url"
	"strings"
	"testing"
)

func TestSanitizedHTML_DropsDataURLsOnLinksAndUnsafeImageData(t *testing.T) {
	src := `<p><a href="data:image/svg+xml;base64,PHN2Zy8+">svg link</a></p>
<p><a href="data:image/png;base64,iVBORw0KGgo=">png link</a></p>
<p><img src="data:image/svg+xml;base64,PHN2Zy8+" alt="svg image"></p>
<p><img src="data:image/png;base64,iVBORw0KGgo=" alt="png image"></p>
`
	res := Render(src, Options{DocID: "doc-current", RawHTML: "sanitized", RemoteImages: false})
	out := res.HTML

	if strings.Contains(strings.ToLower(out), "data:image/svg+xml") {
		t.Fatalf("SVG data URL survived sanitization:\n%s", out)
	}
	if strings.Contains(strings.ToLower(out), `href="data:`) {
		t.Fatalf("data: URL survived on anchor href:\n%s", out)
	}
	if !strings.Contains(out, `src="data:image/png;base64,iVBORw0KGgo="`) {
		t.Fatalf("safe raster data image on <img> was dropped:\n%s", out)
	}
	if !strings.Contains(out, "svg link") || !strings.Contains(out, "png link") {
		t.Fatalf("anchor text should remain after dropping href:\n%s", out)
	}
}

func TestSanitizedHTML_RebindsPreexistingAssetURLsToCurrentDoc(t *testing.T) {
	src := `<p><img src="/__downright_asset__?doc=other-doc&amp;path=pic.png" alt="raw"></p>
<p><img src="/__downright_asset__?doc=other-doc&amp;path=../secret.png" alt="traversal"></p>
`
	res := Render(src, Options{DocID: "doc-current", RawHTML: "sanitized", RemoteImages: false})
	out := html.UnescapeString(res.HTML)

	if strings.Contains(out, "other-doc") {
		t.Fatalf("pre-existing asset URL kept foreign doc id:\n%s", out)
	}
	if !strings.Contains(out, "/__downright_asset__?doc=doc-current&amp;path=pic.png") &&
		!strings.Contains(out, "/__downright_asset__?doc=doc-current&path=pic.png") {
		t.Fatalf("expected rewritten current-doc asset URL:\n%s", out)
	}
	// Traversal path may be rewritten but must remain bound to the current document;
	// the resolver rejects it later.
	if !strings.Contains(out, url.QueryEscape("doc-current")) && !strings.Contains(out, "doc=doc-current") {
		t.Fatalf("expected current doc binding in output:\n%s", out)
	}
}

func TestRenderMarkdownImage_RebindsPreexistingAssetURL(t *testing.T) {
	src := "![pic](/__downright_asset__?doc=other-doc&path=pic.png)\n"
	res := Render(src, Options{DocID: "doc-current", RawHTML: "sanitized"})
	out := html.UnescapeString(res.HTML)
	if strings.Contains(out, "other-doc") {
		t.Fatalf("markdown image kept foreign doc id:\n%s", out)
	}
	if !strings.Contains(out, "doc=doc-current") || !strings.Contains(out, "path=pic.png") {
		t.Fatalf("markdown image not rebound to current doc/path:\n%s", out)
	}
}

func TestMailtoValidationAcrossMarkdownAndRawHTML(t *testing.T) {
	goodSrc := `[mail](mailto:?subject=Hello&body=Line%201%0A%0ALine%202) and <a href="mailto:user@example.com?subject=Hi">raw</a>`
	res := Render(goodSrc, Options{RawHTML: "sanitized"})
	if !strings.Contains(res.HTML, `href="mailto:?subject=Hello&amp;body=Line%201%0A%0ALine%202"`) &&
		!strings.Contains(res.HTML, `href="mailto:?subject=Hello&body=Line%201%0A%0ALine%202"`) {
		t.Fatalf("recipient-less multiline mailto dropped:\n%s", res.HTML)
	}
	if !strings.Contains(res.HTML, `href="mailto:user@example.com?subject=Hi"`) {
		t.Fatalf("valid raw HTML mailto dropped:\n%s", res.HTML)
	}

	badSrc := strings.Join([]string{
		`[bad1](mailto:user@example.com?attach=/etc/passwd)`,
		`[bad2](mailto:user@example.com?subject=Line%0ABcc:evil@example.com)`,
		`[bad3](mailto:foo@bar@baz.com)`,
		`<a href="mailto:user@example.com?attachment=/secret">raw-attach</a>`,
		`<a href="mailto:user@example.com#frag%0A">raw-frag</a>`,
	}, "\n\n")
	badRes := Render(badSrc, Options{RawHTML: "sanitized"})
	if strings.Contains(badRes.HTML, `href="mailto:`) {
		t.Fatalf("unsafe mailto href survived markdown/sanitized rendering:\n%s", badRes.HTML)
	}
}
