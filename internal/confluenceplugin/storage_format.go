package confluenceplugin

import (
	"fmt"
	stdhtml "html"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"golang.org/x/net/html"
)

func findFirstElement(node *html.Node, name string) *html.Node {
	for descendant := range node.Descendants() {
		if dom.NodeName(descendant) == name {
			return descendant
		}
	}
	return nil
}

func innerHTML(node *html.Node) (string, error) {
	var output strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if err := html.Render(&output, child); err != nil {
			return "", fmt.Errorf("serializing Confluence content: %w", err)
		}
	}
	return output.String(), nil
}

const (
	plainTextBodyTag     = "ac:plain-text-body"
	plainTextLinkBodyTag = "ac:plain-text-link-body"
	cdataStart           = "<![CDATA["
	cdataEnd             = "]]>"
)

// NormalizeHTML makes storage-format CDATA and namespaced tags safe for the HTML parser.
// It scans the input once and rewrites:
//   - <ac:plain-text-body> CDATA into <pre><code> with escaped text,
//   - <ac:plain-text-link-body> CDATA into escaped text,
//   - self-closing ac:/ri: elements into explicit start and end tags, because the
//     HTML parser treats unknown self-closing elements as unclosed start tags,
//   - empty paragraphs, which are dropped.
func NormalizeHTML(input string) string {
	var out strings.Builder
	last := 0
	for i := 0; i < len(input); {
		offset := strings.IndexByte(input[i:], '<')
		if offset < 0 {
			break
		}
		i += offset
		end, replacement, ok := normalizeTagAt(input, i)
		if !ok {
			i++
			continue
		}
		if out.Len() == 0 {
			out.Grow(len(input))
		}
		out.WriteString(input[last:i])
		out.WriteString(replacement)
		i, last = end, end
	}
	if last == 0 {
		return input
	}
	out.WriteString(input[last:])
	return out.String()
}

// normalizeTagAt returns the end of the construct starting at input[start] and its replacement.
func normalizeTagAt(input string, start int) (end int, replacement string, ok bool) {
	rest := input[start:]
	switch {
	case strings.HasPrefix(rest, "<"+plainTextBodyTag+">"):
		content, end, ok := cdataBody(input, start, plainTextBodyTag)
		if !ok {
			return 0, "", false
		}
		return end, "<pre><code>" + stdhtml.EscapeString(content) + "</code></pre>", true
	case strings.HasPrefix(rest, "<"+plainTextLinkBodyTag+">"):
		content, end, ok := cdataBody(input, start, plainTextLinkBodyTag)
		if !ok {
			return 0, "", false
		}
		return end, "<" + plainTextLinkBodyTag + ">" + stdhtml.EscapeString(content) + "</" + plainTextLinkBodyTag + ">", true
	case strings.HasPrefix(rest, "<ac:"), strings.HasPrefix(rest, "<ri:"):
		return expandSelfClosingTag(input, start)
	case len(rest) > 2 && (rest[1] == 'p' || rest[1] == 'P'):
		end, ok := emptyParagraphEnd(input, start)
		return end, "", ok
	}
	return 0, "", false
}

// cdataBody matches <tag>\s*<![CDATA[...]]>\s*</tag> and returns the CDATA text.
// The first "]]>" followed by the closing tag ends the body.
func cdataBody(input string, start int, tag string) (content string, end int, ok bool) {
	pos := skipSpace(input, start+len(tag)+2)
	if !strings.HasPrefix(input[pos:], cdataStart) {
		return "", 0, false
	}
	contentStart := pos + len(cdataStart)
	for from := contentStart; ; {
		offset := strings.Index(input[from:], cdataEnd)
		if offset < 0 {
			return "", 0, false
		}
		contentEnd := from + offset
		after := skipSpace(input, contentEnd+len(cdataEnd))
		if strings.HasPrefix(input[after:], "</") && strings.HasPrefix(input[after+2:], tag+">") {
			return input[contentStart:contentEnd], after + len(tag) + 3, true
		}
		from = contentEnd + 1
	}
}

// expandSelfClosingTag turns <ac:name attrs/> into <ac:name attrs></ac:name>.
func expandSelfClosingTag(input string, start int) (end int, replacement string, ok bool) {
	nameStart := start + 1
	nameEnd := nameStart + 3
	for nameEnd < len(input) && isTagNameByte(input[nameEnd]) {
		nameEnd++
	}
	if nameEnd == nameStart+3 {
		return 0, "", false
	}
	closeOffset := strings.IndexAny(input[nameEnd:], "<>")
	if closeOffset < 1 || input[nameEnd+closeOffset] != '>' || input[nameEnd+closeOffset-1] != '/' {
		return 0, "", false
	}
	attrs := input[nameEnd : nameEnd+closeOffset-1]
	if attrs != "" {
		if !isSpace(attrs[0]) {
			return 0, "", false
		}
		// The first whitespace byte always belongs to the attributes.
		attrs = attrs[:1] + strings.TrimRight(attrs[1:], " \t\n\f\r")
	}
	name := input[nameStart:nameEnd]
	return nameEnd + closeOffset + 1, "<" + name + attrs + "></" + name + ">", true
}

// emptyParagraphEnd matches <p/>, <p attrs/> and <p attrs>\s*</p\s*>, case-insensitively.
func emptyParagraphEnd(input string, start int) (end int, ok bool) {
	pos := start + 2
	var tagEnd int
	selfClosing := false
	switch c := input[pos]; {
	case c == '>':
		tagEnd = pos
	case c == '/':
		if pos+1 < len(input) && input[pos+1] == '>' {
			return pos + 2, true
		}
		return 0, false
	case isSpace(c):
		offset := strings.IndexByte(input[pos:], '>')
		if offset < 0 {
			return 0, false
		}
		tagEnd = pos + offset
		selfClosing = input[tagEnd-1] == '/'
	default:
		return 0, false
	}
	// The regex tried the explicit closing tag before the self-closing form.
	closing := skipSpace(input, tagEnd+1)
	if closing+2 >= len(input) || input[closing] != '<' || input[closing+1] != '/' ||
		(input[closing+2] != 'p' && input[closing+2] != 'P') {
		return tagEnd + 1, selfClosing
	}
	closing = skipSpace(input, closing+3)
	if closing >= len(input) || input[closing] != '>' {
		return tagEnd + 1, selfClosing
	}
	return closing + 1, true
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

func skipSpace(input string, pos int) int {
	for pos < len(input) && isSpace(input[pos]) {
		pos++
	}
	return pos
}

func isTagNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
