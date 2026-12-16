package doc

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// DocumentKind identifies how Downright renders and edits an open document.
type DocumentKind string

const (
	// KindMarkdown renders formatted Markdown preview and syntax highlighting.
	KindMarkdown DocumentKind = "markdown"
	// KindPlainText opens the document as a plain-text buffer without Markdown rendering.
	KindPlainText DocumentKind = "plaintext"
)

// ErrUnsupportedFileType is returned when attempting to open a non-Markdown, non-plain-text file.
var ErrUnsupportedFileType = errors.New("unsupported file type")

const maxClassifySampleBytes = 8192

// IsMarkdownPath reports whether path has a recognized Markdown file extension.
func IsMarkdownPath(path string) bool {
	ext := strings.ToLower(filepath.Ext(filepath.Base(strings.TrimSpace(path))))
	switch ext {
	case ".md", ".markdown", ".mdown", ".mkd", ".mkdn", ".mdwn":
		return true
	default:
		return false
	}
}

// ClassifyFile determines whether path + content represent a Markdown file, a plain-text file,
// or an unsupported file type.
func ClassifyFile(path string, content []byte) (DocumentKind, error) {
	if IsMarkdownPath(path) {
		return KindMarkdown, nil
	}
	base := filepath.Base(path)
	ext := strings.ToLower(filepath.Ext(base))

	switch ext {
	case ".txt", ".text", ".log":
		if !isPlainTextSample(content) {
			return "", fmt.Errorf("%w: %s", ErrUnsupportedFileType, base)
		}
		return KindPlainText, nil
	case "":
		if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") {
			return "", fmt.Errorf("%w: %s", ErrUnsupportedFileType, base)
		}
		if isPlainTextSample(content) {
			return KindPlainText, nil
		}
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFileType, base)
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupportedFileType, base)
	}
}

// KindForPath infers the DocumentKind for a destination path from its extension.
func KindForPath(path string) DocumentKind {
	ext := strings.ToLower(filepath.Ext(filepath.Base(path)))
	switch ext {
	case ".txt", ".text", ".log", "":
		return KindPlainText
	default:
		return KindMarkdown
	}
}

func isPlainTextSample(content []byte) bool {
	truncated := len(content) > maxClassifySampleBytes
	sample := content
	if truncated {
		sample = content[:maxClassifySampleBytes]
	}

	for i := 0; i < len(sample); {
		r, size := utf8.DecodeRune(sample[i:])
		if r == utf8.RuneError && size == 1 {
			if truncated && len(sample)-i < utf8.UTFMax && !utf8.FullRune(sample[i:]) {
				break
			}
			return false
		}
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' && r != '\f' && r != '\v' {
			return false
		}
		i += size
	}
	return true
}
