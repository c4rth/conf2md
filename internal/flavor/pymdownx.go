package flavor

import (
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/rs/zerolog/log"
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
		log.Error().Msg("no content found for indented child node")
		return
	}
	write(w, "    "+strings.ReplaceAll(content, "\n", "\n    "))
}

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

func (pymdownx) WriteCollapsedCode(w converter.Writer, title, language, content string) {
	write(w, "??? code \""+title+"\"\n")
	write(w, "    ```"+language+"\n")
	if content != "" {
		write(w, "    "+strings.ReplaceAll(content, "\n", "\n    "))
	}
	write(w, "\n    ```")
}

func (pymdownx) WriteTab(ctx converter.Context, w converter.Writer, label, _ string, body *html.Node) {
	write(w, "\n=== \""+label+"\"\n")
	if body != nil {
		writeIndentedNode(ctx, w, body)
		write(w, "\n")
	}
}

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
	write(w, "!["+alt+"](attachments/"+src+title+")"+attrs)
}

func (pymdownx) Highlight() Delimiters   { return Delimiters{"==", "=="} }
func (pymdownx) Subscript() Delimiters   { return Delimiters{"~", "~"} }
func (pymdownx) Superscript() Delimiters { return Delimiters{"^", "^"} }
