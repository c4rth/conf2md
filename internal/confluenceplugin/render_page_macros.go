package confluenceplugin

import (
	"fmt"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

const maxRemoteMacroDepth = 32

func (cp *Plugin) renderRemoteMacroBody(ctx converter.Context, w converter.Writer, body *html.Node) {
	cp.depth++
	ctx.RenderChildNodes(ctx, w, body)
	cp.depth--
}

func (cp *Plugin) renderMacroInclude(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	if cp.resolver == nil {
		cp.err = fmt.Errorf("include and excerpt-include macros require a Confluence connection")
		return converter.RenderSuccess
	}
	if cp.depth >= maxRemoteMacroDepth {
		cp.err = fmt.Errorf("include nesting exceeds the maximum depth of %d", maxRemoteMacroDepth)
		return converter.RenderSuccess
	}
	body, page, err := cp.resolver.include(ctx, node, cp.space)
	if err != nil {
		cp.err = err
		return converter.RenderSuccess
	}
	if cp.active[page.ID] {
		cp.err = fmt.Errorf("include cycle detected for page %q (%s)", page.Title, page.ID)
		return converter.RenderSuccess
	}
	cp.referencePage(page)
	previousSpace := cp.space
	if page.Space != nil && page.Space.Key != "" {
		cp.space = page.Space.Key
	}
	cp.active[page.ID] = true
	cp.renderRemoteMacroBody(ctx, w, body)
	delete(cp.active, page.ID)
	cp.space = previousSpace
	return converter.RenderSuccess
}

func (cp *Plugin) renderMacroDetailsSummary(ctx converter.Context, w converter.Writer, node *html.Node) converter.RenderStatus {
	if cp.resolver == nil {
		cp.err = fmt.Errorf("detailssummary macro requires a Confluence connection")
		return converter.RenderSuccess
	}
	if cp.depth >= maxRemoteMacroDepth {
		cp.err = fmt.Errorf("remote macro nesting exceeds the maximum depth of %d", maxRemoteMacroDepth)
		return converter.RenderSuccess
	}
	body, pages, err := cp.resolver.detailsSummary(ctx, node, cp.space)
	if err != nil {
		cp.err = err
		return converter.RenderSuccess
	}
	for _, page := range pages {
		cp.referencePage(page)
	}
	cp.renderRemoteMacroBody(ctx, w, body)
	return converter.RenderSuccess
}
