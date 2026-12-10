package flavor

import (
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

// pymdownx targets Python-Markdown with the pymdown-extensions
// (admonition, details, tabbed, mark, tilde, caret) and attr_list.
type pymdownx struct{}

func writeIndentedNode(ctx converter.Context, w converter.Writer, node *html.Node) {
	if node == nil {
		return
	}
	content := renderTrimmed(ctx, node)
	if content == "" {
		return
	}
	write(w, "    "+strings.ReplaceAll(content, "\n", "\n    "))
}

// WriteAdmonition renders a pymdownx admonition.
func (pymdownx) WriteAdmonition(ctx converter.Context, w converter.Writer, acName, title string, collapsed bool, body *html.Node) {
	if collapsed {
		write(w, "\n???")
	} else {
		write(w, "\n!!!")
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = capitalize(acName)
	}
	write(w, " "+acName+" \""+title+"\"\n")
	writeIndentedNode(ctx, w, body)
	write(w, "\n\n")
}

// WriteCollapsedCode renders a collapsible code block.
func (pymdownx) WriteCollapsedCode(w converter.Writer, title, language, content string) {
	write(w, "??? code \""+title+"\"\n")
	write(w, "    ```"+language+"\n")
	if content != "" {
		write(w, "    "+strings.ReplaceAll(content, "\n", "\n    "))
	}
	write(w, "\n    ```")
}

// WriteTab renders a pymdownx tab.
func (pymdownx) WriteTab(ctx converter.Context, w converter.Writer, label, _ string, body *html.Node) {
	write(w, "\n=== \""+label+"\"\n")
	if body != nil {
		writeIndentedNode(ctx, w, body)
		write(w, "\n")
	}
}

// WriteImage renders an image with pymdownx attributes.
func (pymdownx) WriteImage(w converter.Writer, alt, src, title, width, height string) {
	attrs := ""
	if width != "" || height != "" {
		attrs = "{: style=\""
		if width != "" {
			attrs += "width: " + width + "px;"
		}
		if height != "" {
			attrs += "height: " + height + "px;"
		}
		attrs += "\"}"
	}
	if title != "" {
		title = " \"" + title + "\""
	}
	write(w, "!["+alt+"]("+src+title+")"+attrs)
}

// Highlight returns the highlight delimiters.
func (pymdownx) Highlight() Delimiters { return Delimiters{"==", "=="} }

// Subscript returns the subscript delimiters.
func (pymdownx) Subscript() Delimiters { return Delimiters{"~", "~"} }

// Superscript returns the superscript delimiters.
func (pymdownx) Superscript() Delimiters { return Delimiters{"^", "^"} }
