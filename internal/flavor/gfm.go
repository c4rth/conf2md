package flavor

import (
	stdhtml "html"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

// gfm targets GitHub Flavored Markdown: alerts, <details> and inline HTML.
type gfm struct{}

// gfmAlerts maps admonition names to GitHub alert types. Names that are not
// listed are rendered as plain blockquotes.
var gfmAlerts = map[string]string{
	"info":              "NOTE",
	"note":              "NOTE",
	"tip":               "TIP",
	"success":           "TIP",
	"important":         "IMPORTANT",
	"warning":           "WARNING",
	"underconstruction": "WARNING",
	"error":             "CAUTION",
}

func writeDetails(w converter.Writer, summary, body string) {
	write(w, "\n<details>\n<summary>"+stdhtml.EscapeString(summary)+"</summary>\n\n")
	write(w, body)
	write(w, "\n\n</details>\n\n")
}

// WriteAdmonition renders a GitHub-style alert or details block.
func (gfm) WriteAdmonition(ctx converter.Context, w converter.Writer, acName, title string, collapsed bool, body *html.Node) {
	title = strings.TrimSpace(title)
	content := renderTrimmed(ctx, body)
	if collapsed {
		if title == "" {
			title = capitalize(acName)
		}
		writeDetails(w, title, content)
		return
	}

	var lines []string
	if alert, ok := gfmAlerts[acName]; ok {
		lines = append(lines, "[!"+alert+"]")
	}
	if title != "" {
		lines = append(lines, "**"+title+"**", "")
	}
	if content != "" {
		lines = append(lines, strings.Split(content, "\n")...)
	}
	write(w, "\n")
	for _, line := range lines {
		if line == "" {
			write(w, ">\n")
		} else {
			write(w, "> "+line+"\n")
		}
	}
	write(w, "\n")
}

// WriteCollapsedCode renders a collapsible code block.
func (gfm) WriteCollapsedCode(w converter.Writer, title, language, content string) {
	writeDetails(w, title, "```"+language+"\n"+content+"\n```")
}

// WriteTab renders a tab as a titled section.
func (gfm) WriteTab(ctx converter.Context, w converter.Writer, _, title string, body *html.Node) {
	write(w, "\n**"+title+"**\n\n")
	if content := renderTrimmed(ctx, body); content != "" {
		write(w, content+"\n\n")
	}
}

// WriteImage renders an image, using HTML when a size is given.
func (gfm) WriteImage(w converter.Writer, alt, src, title, width, height string) {
	if width == "" && height == "" {
		if title != "" {
			title = " \"" + title + "\""
		}
		write(w, "!["+alt+"]("+src+title+")")
		return
	}
	img := "<img src=\"" + stdhtml.EscapeString(src) + "\" alt=\"" + stdhtml.EscapeString(alt) + "\""
	if title != "" {
		img += " title=\"" + stdhtml.EscapeString(title) + "\""
	}
	if width != "" {
		img += " width=\"" + stdhtml.EscapeString(width) + "\""
	}
	if height != "" {
		img += " height=\"" + stdhtml.EscapeString(height) + "\""
	}
	write(w, img+">")
}

// Highlight returns the highlight delimiters.
func (gfm) Highlight() Delimiters { return Delimiters{"<mark>", "</mark>"} }

// Subscript returns the subscript delimiters.
func (gfm) Subscript() Delimiters { return Delimiters{"<sub>", "</sub>"} }

// Superscript returns the superscript delimiters.
func (gfm) Superscript() Delimiters { return Delimiters{"<sup>", "</sup>"} }
