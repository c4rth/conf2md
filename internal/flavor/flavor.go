// Package flavor holds every piece of Markdown output that depends on the
// target flavor. Renderers must not emit flavor-specific syntax themselves;
// each flavor lives in its own file (pymdownx.go, gfm.go).
package flavor

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/c4rth/conf2md/internal/bufpool"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

const (
	MarkdownPymdownx = "pymdownx"
	MarkdownGFM      = "gfm"
)

// Delimiters wrap the content of an inline element.
type Delimiters struct {
	Open, Close string
}

// Flavor renders constructs that Markdown dialects express differently.
type Flavor interface {
	// WriteAdmonition renders a call-out box. An empty title means "use the default".
	WriteAdmonition(ctx converter.Context, w converter.Writer, acName, title string, collapsed bool, body *html.Node)
	// WriteCollapsedCode renders a collapsed code block.
	WriteCollapsedCode(w converter.Writer, title, language, content string)
	// WriteTab renders one tab. label is the title as pymdownx displays it, which may contain markup.
	WriteTab(ctx converter.Context, w converter.Writer, label, title string, body *html.Node)
	WriteImage(w converter.Writer, alt, src, title, width, height string)
	Highlight() Delimiters
	Subscript() Delimiters
	Superscript() Delimiters
}

// New returns the flavor for the given name, defaulting to pymdownx.
func New(name string) Flavor {
	if name == MarkdownGFM {
		return gfm{}
	}
	return pymdownx{}
}

func write(w converter.Writer, s string) {
	_, _ = w.WriteString(s)
}

func renderTrimmed(ctx converter.Context, node *html.Node) string {
	if node == nil {
		return ""
	}
	body := bufpool.Get()
	defer bufpool.Put(body)
	ctx.RenderNodes(ctx, body, node)
	return strings.Trim(body.String(), "\n")
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	first, size := utf8.DecodeRuneInString(s)
	if first == utf8.RuneError && size == 1 {
		return s
	}
	return string(unicode.ToUpper(first)) + s[size:]
}
