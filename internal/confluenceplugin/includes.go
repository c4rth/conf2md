package confluenceplugin

import (
	"context"
	"fmt"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"golang.org/x/net/html"

	"conf2md/internal/goconfluence"
)

func (r *Resolver) include(ctx context.Context, macro *html.Node, space string) (*html.Node, *goconfluence.Content, error) {
	if r.source == nil {
		return nil, nil, fmt.Errorf("cannot resolve %s macro without a Confluence connection", macroName(macro))
	}
	target, err := r.resolvePageReference(ctx, macro, space)
	if err != nil {
		return nil, nil, fmt.Errorf("resolving %s macro: %w", macroName(macro), err)
	}
	doc, err := r.parsedBody(ctx, target)
	if err != nil {
		return nil, nil, err
	}
	if macroName(macro) == "excerpt-include" {
		doc, err = firstExcerptBody(doc)
		if err != nil {
			return nil, nil, fmt.Errorf("resolving excerpt-include for page %q: %w", target.Title, err)
		}
	}
	return doc, target, nil
}

func (r *Resolver) resolvePageReference(ctx context.Context, macro *html.Node, currentSpace string) (*goconfluence.Content, error) {
	title, space, pageID := includePageReference(macro)
	if space == "" {
		space = currentSpace
	}
	if pageID == "" {
		if title == "" {
			return nil, fmt.Errorf("macro does not specify a page")
		}
		if space == "" {
			return nil, fmt.Errorf("no space key is available for page %q", title)
		}
		refKey := space + "\x00" + title
		r.mu.Lock()
		id, ok := r.refs[refKey]
		r.mu.Unlock()
		if ok {
			pageID = id
		} else {
			value, err := r.do(ctx, "reference\x00"+refKey, func() (any, error) {
				r.mu.Lock()
				id, ok := r.refs[refKey]
				r.mu.Unlock()
				if ok {
					return id, nil
				}

				id, err := r.source.ResolvePageID(ctx, space, title)
				if err != nil {
					return nil, fmt.Errorf("finding page %q in space %q: %w", title, space, err)
				}
				r.mu.Lock()
				r.refs[refKey] = id
				r.mu.Unlock()
				return id, nil
			})
			if err != nil {
				return nil, err
			}
			var valid bool
			pageID, valid = value.(string)
			if !valid {
				return nil, fmt.Errorf("finding page %q in space %q returned an invalid result", title, space)
			}
		}
	}
	page, err := r.getPage(ctx, pageID)
	if err != nil {
		return nil, fmt.Errorf("fetching page %q: %w", title, err)
	}
	return page, nil
}

func includePageReference(macro *html.Node) (title, space, pageID string) {
	parameters := macroParameters(macro)
	title = parameters[""]
	if title == "" {
		title = parameters["page"]
	}
	pageNode := findFirstElement(macro, "ri:page")
	if pageNode != nil {
		pageID = dom.GetAttributeOr(pageNode, "ri:content-id", "")
		space = dom.GetAttributeOr(pageNode, "ri:space-key", "")
		if pageTitle := dom.GetAttributeOr(pageNode, "ri:content-title", ""); pageTitle != "" {
			title = pageTitle
		}
	}
	if spaceNode := findFirstElement(macro, "ri:space"); space == "" && spaceNode != nil {
		space = dom.GetAttributeOr(spaceNode, "ri:space-key", "")
	}
	if space == "" {
		if explicitSpace, pageTitle, ok := strings.Cut(title, ":"); ok {
			space, title = explicitSpace, pageTitle
		}
	}
	return strings.TrimSpace(title), strings.TrimSpace(space), pageID
}

func firstExcerptBody(doc *html.Node) (*html.Node, error) {
	for node := range doc.Descendants() {
		if macroName(node) != "excerpt" {
			continue
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			switch dom.NodeName(child) {
			case "ac:rich-text-body", "ac:plain-text-body":
				return child, nil
			case "pre":
				// Normalization turns a CDATA plain-text body into a code block.
				body := &html.Node{Type: html.DocumentNode}
				node.RemoveChild(child)
				body.AppendChild(child)
				return body, nil
			}
		}
		return nil, fmt.Errorf("excerpt macro has no body")
	}
	return nil, fmt.Errorf("page has no excerpt macro")
}
