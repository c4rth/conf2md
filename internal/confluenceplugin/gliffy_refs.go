package confluenceplugin

import (
	"slices"

	"golang.org/x/net/html"
)

// GliffyReference identifies a Gliffy diagram that is an attachment of another page.
type GliffyReference struct {
	PageID string
	Name   string
}

// ParseStorage normalizes Confluence storage markup and parses it once.
func ParseStorage(content string) (*html.Node, error) {
	return parseStorage(content)
}

// GliffyReferences lists the Gliffy diagrams in doc that live on pages other than currentPageID.
// It only reads the tree, so it can run before or after rendering.
func GliffyReferences(doc *html.Node, currentPageID string) []GliffyReference {
	var references []GliffyReference
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		if macroName(node) == "gliffy" {
			parameters := macroParameters(node)
			pageID, name := parameters["pageid"], parameters["name"]
			if pageID != "" && pageID != currentPageID && name != "" {
				references = append(references, GliffyReference{PageID: pageID, Name: name})
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			visit(child)
		}
	}
	visit(doc)
	return references
}

func cloneTree(node *html.Node) *html.Node {
	clone := &html.Node{
		Type:      node.Type,
		DataAtom:  node.DataAtom,
		Data:      node.Data,
		Namespace: node.Namespace,
		Attr:      slices.Clone(node.Attr),
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		clone.AppendChild(cloneTree(child))
	}
	return clone
}
