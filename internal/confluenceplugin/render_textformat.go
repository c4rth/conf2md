package confluenceplugin

import (
	"strings"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/flavor"
)

// textFormatTag maps inline formatting tags to the Markdown delimiter wrapped around their content.
// Flavor-specific tags (span highlight, sub, sup) are resolved through the flavor instead.
var textFormatTag = map[string]string{
	"pre":    "`",
	"span":   "",
	"u":      "ins",
	"sub":    "",
	"sup":    "",
	"strong": "**",
	"b":      "**",
	"em":     "_",
	"i":      "_",
	"s":      "~~",
	"del":    "~~",
}

func (cp *Plugin) isTextFormatTag(name string) bool {
	_, ok := textFormatTag[name]
	return ok
}

func (cp *Plugin) renderTextFormatting(ctx converter.Context, w converter.Writer, node *html.Node, name string) converter.RenderStatus {
	switch name {
	case "pre":
		return cp.renderPreCode(ctx, w, node)
	case "span":
		return cp.renderSpan(ctx, w, node)
	case "sub":
		return cp.renderWrapped(ctx, w, node, cp.flavor.Subscript())
	case "sup":
		return cp.renderWrapped(ctx, w, node, cp.flavor.Superscript())
	case "u":
		return cp.renderTextWithTag(ctx, w, node, textFormatTag[name])
	default:
		return cp.renderTextWithDelimiter(ctx, w, node, textFormatTag[name])
	}
}

func (cp *Plugin) renderWrapped(ctx converter.Context, w converter.Writer, node *html.Node, d flavor.Delimiters) converter.RenderStatus {
	writeString(w, d.Open)
	ctx.RenderChildNodes(ctx, w, node)
	writeString(w, d.Close)
	return converter.RenderSuccess
}

func (cp *Plugin) renderTextWithTag(ctx converter.Context, w converter.Writer, node *html.Node, tag string) converter.RenderStatus {
	writeString(w, "<"+tag+">")
	ctx.RenderChildNodes(ctx, w, node)
	writeString(w, "</"+tag+">")
	return converter.RenderSuccess
}

func (cp *Plugin) renderTextWithDelimiter(ctx converter.Context, w converter.Writer, node *html.Node, delimiter string) converter.RenderStatus {
	writeString(w, delimiter)
	ctx.RenderChildNodes(ctx, w, node)
	writeString(w, delimiter)
	return converter.RenderSuccess
}

func (cp *Plugin) renderPreCode(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	if node.FirstChild != nil {
		format := dom.NodeName(node.FirstChild)
		if format == "code" {
			ctx.RenderChildNodes(ctx, w, node.FirstChild)
			return converter.RenderSuccess
		}
	}
	return cp.renderTextWithDelimiter(ctx, w, node, "`")
}

func (cp *Plugin) renderSpan(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	style := dom.GetAttributeOr(node, "style", "")
	if strings.Contains(style, "background-color:") {
		return cp.renderWrapped(ctx, w, node, cp.flavor.Highlight())
	}
	ctx.RenderChildNodes(ctx, w, node)
	return converter.RenderSuccess
}
