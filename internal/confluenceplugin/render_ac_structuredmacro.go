package confluenceplugin

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/JohannesKaufmann/html-to-markdown/v2/marker"
	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/bufpool"
	"github.com/c4rth/conf2md/internal/storage"
)

type macroRenderer func(*Plugin, converter.Context, converter.Writer, *html.Node) converter.RenderStatus

var macroRenderers = map[string]macroRenderer{
	"include":         (*Plugin).renderMacroInclude,
	"excerpt-include": (*Plugin).renderMacroInclude,
	"detailssummary":  (*Plugin).renderMacroDetailsSummary,
	"info":            admonitionRenderer("info"),
	"warning":         admonitionRenderer("warning"),
	"note":            admonitionRenderer("note"),
	"tip":             admonitionRenderer("tip"),
	"success":         admonitionRenderer("success"),
	"error":           admonitionRenderer("error"),
	"anchor": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroAnchor(w, node)
	},
	"excerpt": (*Plugin).renderMacroExcerpt,
	"status": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroStatus(w, node)
	},
	"code": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroCode(w, node)
	},
	"noformat": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroCode(w, node)
	},
	"expand": (*Plugin).renderMacroExpand,
	"gliffy": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroGliffy(w, node)
	},
	"sp-infobulle": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroSpInfobulle(w, node)
	},
	"toc": func(cp *Plugin, _ converter.Context, _ converter.Writer, _ *html.Node) converter.RenderStatus {
		return cp.renderMacroToc("toc")
	},
	"underconstruction": func(cp *Plugin, ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroUnderConstruction(ctx, w, node, "underconstruction")
	},
	"view-file": func(cp *Plugin, _ converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroViewFile(w, node)
	},
	"tabs-group": func(cp *Plugin, _ converter.Context, _ converter.Writer, _ *html.Node) converter.RenderStatus {
		return cp.renderMacroTabsGroup("tabs-group")
	},
	"tab-pane":            (*Plugin).renderMacroTabNav,
	"horizontal-nav-item": (*Plugin).renderMacroTabNav,
	"panel":               (*Plugin).renderMacroPanel,
	"section":             (*Plugin).renderMacroSection,
	"details":             (*Plugin).renderMacroDetails,
}

func admonitionRenderer(name string) macroRenderer {
	return func(cp *Plugin, ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
		return cp.renderMacroAdmonition(ctx, w, node, name)
	}
}

func (cp *Plugin) renderAcStructuredMacro(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	acName, found := dom.GetAttribute(node, "ac:name")
	if !found {
		return converter.RenderSuccess
	}
	cp.logger.Debug().Str("name", acName).Msg("found structured macro")
	if render, ok := macroRenderers[acName]; ok {
		return render(cp, ctx, w, node)
	}
	if strings.Contains(acName, "nav-grou") {
		return cp.renderMacroTabsGroup(acName)
	}
	cp.logger.Warn().Str("name", acName).Msg("unknown macro")
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroAnchor(w converter.Writer, node *html.Node) converter.RenderStatus {
	id := getAcParameterText(node, "id")
	writeString(w, "<a id=\""+id+"\"></a>")
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroAdmonition(ctx converter.Context, w converter.Writer, node *html.Node, acName string) converter.RenderStatus {
	title := getAcParameterText(node, "title")
	collapsed := getAcParameterText(node, "collapse") == "true"
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	cp.flavor.WriteAdmonition(ctx, w, acName, title, collapsed, richTextNode)
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroCode(w converter.Writer, node *html.Node) converter.RenderStatus {
	title := getAcParameterText(node, "title")
	language := getAcParameterText(node, "language")
	collapsed := getAcParameterText(node, "collapse") == "true"
	codeNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "pre"
	})
	var content string
	if codeNode != nil {
		content = dom.CollectText(codeNode)
	}

	if collapsed {
		if title == "" {
			title = "Code"
		}
		content = strings.ReplaceAll(content, "\\n", "\n")
		content = strings.ReplaceAll(content, "<br/>", "\n")
		cp.flavor.WriteCollapsedCode(w, title, language, content)
	} else {
		if title != "" {
			writeString(w, "**"+title+"**\n\n")
		}
		writeString(w, "```"+language+"\n")
		writeString(w, content)
		writeString(w, "\n```\n")
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroGliffy(w converter.Writer, node *html.Node) converter.RenderStatus {
	alt := getAcParameterText(node, "displayName")
	src := storage.SanitizeFilename(getAcParameterText(node, "name"))
	writeString(w, "!["+alt+"]"+"(attachments/"+src+".png)")
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroUnderConstruction(ctx converter.Context, w converter.Writer, node *html.Node, acName string) converter.RenderStatus {
	writeString(w, "\n")
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	cp.flavor.WriteAdmonition(ctx, w, acName, "This page is under construction", false, richTextNode)
	return converter.RenderSuccess
}

func getBackgroundColor(color string) string {
	switch strings.ToLower(color) {
	case "paleturquoise":
		return "rgb(175, 238, 238)"
	case "oldmace":
		return "rgb(253, 245, 230)"
	case "lightyellow":
		return "rgb(255, 255, 224)"
	case "azure":
		return "rgb(240, 255, 255)"
	case "lightgrey":
		return "rgb(211, 211, 211)"
	case "honeydew":
		return "rgb(240, 255, 240)"
	default:
		return "rgb(245, 245, 245)"
	}
}

func (cp *Plugin) renderMacroViewFile(w converter.Writer, node *html.Node) converter.RenderStatus {
	name := getAcParameterText(node, "name")
	if name != "" {
		attachmentNode := dom.FindFirstNode(node, func(n *html.Node) bool {
			return dom.NodeName(n) == "ri:attachment"
		})
		if attachmentNode != nil {
			filename := storage.SanitizeFilename(dom.GetAttributeOr(attachmentNode, "ri:filename", ""))
			writeString(w, "!["+name+"](attachments/"+filename+")")
		}
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroSpInfobulle(w converter.Writer, node *html.Node) converter.RenderStatus {
	background := getAcParameterText(node, "Background")
	term := getAcParameterText(node, "Term")
	description := getAcParameterText(node, "Description")
	writeString(w, "<span title=\""+description+"\" style=\"background-color:"+getBackgroundColor(background)+"\">"+term+"</span>")
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroTabsGroup(acName string) converter.RenderStatus {
	return converter.RenderTryNext
}

func (cp *Plugin) renderMacroExpand(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	title := getAcParameterText(node, "title")
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	if richTextNode != nil {
		cp.flavor.WriteAdmonition(ctx, w, "question", title, true, richTextNode)
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroExcerpt(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	hidden := getAcParameterText(node, "hidden")
	if hidden == "true" {
		writeString(w, "<!-- Excerpt hidden -->")
	} else {
		ctx.RenderChildNodes(ctx, w, node)
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroStatus(w converter.Writer, node *html.Node) converter.RenderStatus {
	color := getAcParameterText(node, "colour")
	title := getAcParameterText(node, "title")
	if color == "" {
		color = "grey"
	}
	color = transparentColor(color, 0.3)
	writeString(w, "<mark style=\"background-color:"+color+"; padding: 0.2em;\">"+title+"</mark>")
	return converter.RenderSuccess
}

// statusColors maps the colours offered by the Confluence status macro to the
// Material Design 500 shades.
var statusColors = map[string][3]uint8{
	"grey":   {0x9e, 0x9e, 0x9e},
	"gray":   {0x9e, 0x9e, 0x9e},
	"red":    {0xf4, 0x43, 0x36},
	"yellow": {0xff, 0xeb, 0x3b},
	"green":  {0x4c, 0xaf, 0x50},
	"blue":   {0x21, 0x96, 0xf3},
	"purple": {0x9c, 0x27, 0xb0},
}

// transparentColor returns a named or hex colour as rgba() with the given alpha (0 is fully
// transparent, 1 is opaque). Unrecognised colours are returned unchanged.
func transparentColor(color string, alpha float64) string {
	rgb, ok := parseColor(color)
	if !ok {
		return color
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %s)", rgb[0], rgb[1], rgb[2], strconv.FormatFloat(alpha, 'f', -1, 64))
}

func parseColor(color string) ([3]uint8, bool) {
	color = strings.ToLower(strings.TrimSpace(color))
	if rgb, ok := statusColors[color]; ok {
		return rgb, true
	}
	hex, ok := strings.CutPrefix(color, "#")
	if !ok {
		return [3]uint8{}, false
	}
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return [3]uint8{}, false
	}
	value, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return [3]uint8{}, false
	}
	return [3]uint8{uint8(value >> 16), uint8(value >> 8), uint8(value)}, true
}

func (cp *Plugin) renderMacroTabNav(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	name := getAcParameterText(node, "name")
	if name == "" {
		name = "Tab"
	}
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	cp.flavor.WriteTab(ctx, w, "<span style=\"font-size: 1rem\">"+name+"</span>", name, richTextNode)
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroToc(acName string) converter.RenderStatus {
	cp.logger.Warn().Str("name", acName).Msg("rendering toc macro - skipped")
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroPanel(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	if richTextNode != nil {
		cp.flavor.WriteAdmonition(ctx, w, "quote", " ", false, richTextNode)
	}
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroSection(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	richTextNode := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.NodeName(n) == "ac:rich-text-body"
	})
	if richTextNode != nil {
		columns := findSectionColumns(richTextNode)
		if len(columns) > 0 {
			cp.renderSectionColumns(ctx, w, columns)
			return converter.RenderSuccess
		}
		return converter.RenderTryNext
	}
	return converter.RenderSuccess
}

func findSectionColumns(node *html.Node) []*html.Node {
	var columns []*html.Node
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if dom.NodeName(n) == "ac:structured-macro" {
			if dom.GetAttributeOr(n, "ac:name", "") == "column" {
				columns = append(columns, n)
			}
			return
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		visit(child)
	}
	return columns
}

func (cp *Plugin) renderSectionColumns(ctx converter.Context, w converter.Writer, columns []*html.Node) {
	renderRow := func(cells []string) {
		writeString(w, "|")
		for _, cell := range cells {
			writeString(w, " "+cell+" |")
		}
		writeString(w, "\n")
	}

	writeString(w, "\n\n")
	renderRow(make([]string, len(columns)))
	separators := make([]string, len(columns))
	for i := range separators {
		separators[i] = "---"
	}
	renderRow(separators)

	cells := make([]string, len(columns))
	for i, column := range columns {
		body := dom.FindFirstNode(column, func(n *html.Node) bool {
			return dom.NodeName(n) == "ac:rich-text-body"
		})
		if body == nil {
			continue
		}
		content := bufpool.Get()
		ctx.RenderNodes(ctx, content, body)
		rendered := bytes.Replace(content.Bytes(), []byte{byte(marker.MarkerEscaping), '|'}, []byte(`\|`), -1)
		bufpool.Put(content)
		rendered = ctx.UnEscapeContent(rendered)
		cell := strings.TrimSpace(string(rendered))
		cell = strings.ReplaceAll(cell, "\n", "<br />")
		cells[i] = cell
	}
	renderRow(cells)
	writeString(w, "\n")
}

func (cp *Plugin) renderMacroDetails(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	ctx.RenderChildNodes(ctx, w, node)
	return converter.RenderSuccess
}

//

func getAcParameterText(node *html.Node, paramName string) string {
	first := dom.FindFirstNode(node, func(n *html.Node) bool {
		return dom.GetAttributeOr(n, "ac:name", "") == paramName
	})
	if first == nil {
		return ""
	}
	return dom.CollectText(first)
}
