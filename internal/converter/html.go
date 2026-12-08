package converter

import (
	"fmt"
	stdhtml "html"
	"regexp"
	"strings"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/base"
	"github.com/JohannesKaufmann/html-to-markdown/v2/plugin/commonmark"
	"golang.org/x/net/html"

	"conf2md/internal/confluenceplugin"
	"conf2md/internal/flavor"
	table "conf2md/internal/tableplugin"
)

var plainTextBody = regexp.MustCompile(
	`(?s)<ac:plain-text-body>\s*<!\[CDATA\[(.*?)\]\]>\s*</ac:plain-text-body>`,
)

// emptyParagraph matches <p></p>, <p> </p>, <p/> and the same forms with attributes.
var emptyParagraph = regexp.MustCompile(`(?i)<p(?:\s[^>]*)?(?:/>|>\s*</p\s*>)`)

func newConfluenceConverter(flavor string) *converter.Converter {
	return converter.NewConverter(
		converter.WithPlugins(
			confluenceplugin.NewConfluencePlugin(flavor),
			base.NewBasePlugin(),
			commonmark.NewCommonmarkPlugin(
				commonmark.WithEmDelimiter("_"),
				commonmark.WithStrongDelimiter("**"),
				commonmark.WithBulletListMarker("-"),
			),
			table.NewTablePlugin(
				table.WithNewlineBehavior(table.NewlineBehaviorPreserve),
				table.WithCellPaddingBehavior(table.CellPaddingBehaviorMinimal),
			),
		),
	)
}

var confluenceConverters = map[string]*converter.Converter{
	flavor.MarkdownPymdownx: newConfluenceConverter(flavor.MarkdownPymdownx),
	flavor.MarkdownGFM:      newConfluenceConverter(flavor.MarkdownGFM),
}

// selfClosingNamespacedTag matches <ac:.../> and <ri:.../>. The HTML parser ignores the
// trailing slash on unknown elements and would nest the following siblings inside them.
var selfClosingNamespacedTag = regexp.MustCompile(`<((?:ac|ri):[\w-]+)((?:\s[^<>]*?)?)\s*/>`)

var plainTextLinkBody = regexp.MustCompile(
	`(?s)(<ac:plain-text-link-body>)\s*<!\[CDATA\[(.*?)\]\]>\s*(</ac:plain-text-link-body>)`,
)

func expandSelfClosingTags(input string) string {
	return selfClosingNamespacedTag.ReplaceAllString(input, "<$1$2></$1>")
}

// convertPlainTextLinkBodies turns CDATA, which the HTML parser keeps as a comment, into text.
func convertPlainTextLinkBodies(input string) string {
	return plainTextLinkBody.ReplaceAllStringFunc(input, func(match string) string {
		parts := plainTextLinkBody.FindStringSubmatch(match)
		return parts[1] + stdhtml.EscapeString(parts[2]) + parts[3]
	})
}

func convertPlainTextBodies(input string) string {
	matches := plainTextBody.FindAllStringSubmatchIndex(input, -1)
	if len(matches) == 0 {
		return input
	}

	var result strings.Builder
	lastEnd := 0
	for _, match := range matches {
		result.WriteString(input[lastEnd:match[0]])
		result.WriteString("<pre><code>")
		result.WriteString(stdhtml.EscapeString(input[match[2]:match[3]]))
		result.WriteString("</code></pre>")
		lastEnd = match[1]
	}
	result.WriteString(input[lastEnd:])
	return result.String()
}

func sanitizeConfluenceHTML(input string) string {
	input = convertPlainTextLinkBodies(convertPlainTextBodies(input))
	// Code blocks are converted first so that their escaped content is never altered.
	return emptyParagraph.ReplaceAllString(expandSelfClosingTags(input), "")
}

// convertConfluenceToMarkdown converts to the default (pymdownx) flavor.
func convertConfluenceToMarkdown(content string) ([]byte, error) {
	return convertConfluenceToMarkdownFlavor(content, flavor.MarkdownPymdownx)
}

func convertConfluenceToMarkdownFlavor(content, flavorName string) ([]byte, error) {
	conv, ok := confluenceConverters[flavorName]
	if !ok {
		conv = confluenceConverters[flavor.MarkdownPymdownx]
	}
	cleanedContent := sanitizeConfluenceHTML(content)
	doc, err := html.Parse(strings.NewReader(cleanedContent))
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}
	markdown, err := conv.ConvertNode(doc)
	if err != nil {
		return nil, fmt.Errorf("converting HTML to Markdown: %w", err)
	}
	return markdown, nil
}
