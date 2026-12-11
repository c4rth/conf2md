package confluenceplugin

import (
	"strings"

	"github.com/c4rth/conf2md/internal/bufpool"
	"github.com/c4rth/conf2md/internal/emoji"
	"github.com/c4rth/conf2md/internal/storage"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"

	"golang.org/x/net/html"
)

// unknownEmoji replaces emojis that have no pymdownx shortcode.
const unknownEmoji = ":interrobang:"

func (cp *Plugin) renderAcEmoticon(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	if emojiID, found := dom.GetAttribute(node, "ac:emoji-id"); found {
		value, found := emoji.Get(emojiID)
		if !found {
			value = unknownEmoji
		}
		writeString(w, value+" ")
		return converter.RenderSuccess
	}
	if name, found := dom.GetAttribute(node, "ac:name"); found {
		if value, known := legacyEmoticons[name]; known {
			writeString(w, value+" ")
		}
		return converter.RenderSuccess
	}
	return converter.RenderTryNext
}

// legacyEmoticons maps the ac:name values of Confluence's classic emoticons to Unicode.
var legacyEmoticons = map[string]string{
	"smile":       "🙂",
	"sad":         "🙁",
	"cheeky":      "😛",
	"laugh":       "😃",
	"wink":        "😉",
	"thumbs-up":   "👍",
	"thumbs-down": "👎",
	"information": "ℹ️",
	"tick":        "✅",
	"cross":       "❌",
	"warning":     "⚠️",
	"question":    "❓",
	"light-on":    "💡",
	"light-off":   "💡",
	"yellow-star": "⭐",
	"red-star":    "⭐",
	"green-star":  "⭐",
	"blue-star":   "⭐",
}

func (cp *Plugin) renderAcImage(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	altName := dom.GetAttributeOr(node, "ac:alt", "")
	attachment := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ri:attachment"
	})
	src := ""
	if attachment != nil {
		src = "attachments/" + storage.SanitizeFilename(dom.GetAttributeOr(attachment, "ri:filename", ""))
	} else if external := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ri:url"
	}); external != nil {
		src = strings.TrimSpace(dom.GetAttributeOr(external, "ri:value", ""))
	}
	title := dom.GetAttributeOr(node, "ac:title", "")
	width := dom.GetAttributeOr(node, "ac:width", "")
	height := dom.GetAttributeOr(node, "ac:height", "")
	cp.flavor.WriteImage(w, altName, src, title, width, height)
	return converter.RenderSuccess
}

func (cp *Plugin) renderAcLink(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	label := linkLabel(ctx, node)
	if attachment := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ri:attachment"
	}); attachment != nil {
		name := dom.GetAttributeOr(attachment, "ri:filename", "")
		if label == "" {
			label = name
		}
		writeString(w, "["+label+"](attachments/"+storage.SanitizeFilename(name)+")")
		return converter.RenderSuccess
	}

	// The anchor belongs to ac:link; older markup may place it on the page reference.
	anchor := dom.GetAttributeOr(node, "ac:anchor", "")
	if page := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ri:page"
	}); page != nil {
		if anchor == "" {
			anchor = dom.GetAttributeOr(page, "ac:anchor", "")
		}
		if anchor != "" {
			anchor = "#" + strings.ReplaceAll(anchor, " ", "-")
		}
		title := dom.GetAttributeOr(page, "ri:content-title", "")
		if label == "" {
			label = title
		}
		writeString(w, "["+label+"]("+storage.SanitizeFilename(title)+anchor+")")
		return converter.RenderSuccess
	}

	if dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ri:user"
	}) != nil {
		cp.logger.Warn().Msg("user link NOT supported")
		return converter.RenderSuccess
	}
	if anchor != "" {
		writeString(w, "["+label+"](#"+strings.ReplaceAll(anchor, " ", "-")+")")
	}
	return converter.RenderSuccess
}

// linkLabel returns the explicit link body: rich content is rendered, plain text is used as-is.
func linkLabel(ctx converter.Context, node *html.Node) string {
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		switch dom.NodeName(child) {
		case "ac:link-body":
			content := bufpool.Get()
			defer bufpool.Put(content)
			ctx.RenderChildNodes(ctx, content, child)
			return strings.TrimSpace(content.String())
		case "ac:plain-text-link-body":
			return strings.TrimSpace(dom.CollectText(child))
		}
	}
	return ""
}

func (cp *Plugin) renderAcPlainText(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	ctx.RenderChildNodes(ctx, w, node)
	return converter.RenderSuccess
}

func (cp *Plugin) renderAcRichText(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	ctx.RenderChildNodes(ctx, w, node)
	return converter.RenderSuccess
}

func (cp *Plugin) renderAcTaskList(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	for task := range node.ChildNodes() {
		taskStatus := dom.FindFirstNode(task, func(n *html.Node) bool {
			return dom.NodeName(n) == "ac:task-status"
		})
		if taskStatus == nil {
			continue
		}
		status := dom.CollectText(taskStatus) == "complete"
		taskBody := dom.FindFirstNode(task, func(n *html.Node) bool {
			return dom.NodeName(n) == "ac:task-body"
		})
		writeString(w, " - [")
		if status {
			writeString(w, "x")
		} else {
			writeString(w, " ")
		}
		writeString(w, "]   ")
		ctx.RenderChildNodes(ctx, w, taskBody)
		writeString(w, "\n")
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderInlineCommentMarker(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	ctx.RenderChildNodes(ctx, w, n)
	return converter.RenderSuccess
}
