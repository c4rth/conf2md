package confluenceplugin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/JohannesKaufmann/dom"
	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

// Source supplies remote content needed to resolve Confluence macros.
type Source interface {
	ResolvePageID(context.Context, string, string) (string, error)
	GetPage(context.Context, string, bool) (*goconfluence.Content, error)
	Search(context.Context, goconfluence.SearchQuery) (*goconfluence.Search, error)
}

type parsedPage struct {
	body   *html.Node
	gliffy []GliffyReference
}

type inFlightCall struct {
	done       chan struct{}
	value      any
	err        error
	panicValue any
	panicked   bool
}

// Resolver fetches content for macro renderers and caches referenced pages.
// It is safe for concurrent use; the network calls run outside the lock.
type Resolver struct {
	source   Source
	mu       sync.Mutex
	pages    map[string]*goconfluence.Content
	refs     map[string]string
	parsed   map[string]*parsedPage
	inFlight map[string]*inFlightCall
}

// NewResolver returns a Resolver that loads pages from source.
func NewResolver(source Source) *Resolver {
	return &Resolver{
		source:   source,
		pages:    make(map[string]*goconfluence.Content),
		refs:     make(map[string]string),
		parsed:   make(map[string]*parsedPage),
		inFlight: make(map[string]*inFlightCall),
	}
}

// parsedBody returns a private copy of the page's parsed storage, parsing each page only once.
func (r *Resolver) parsedBody(ctx context.Context, page *goconfluence.Content) (*html.Node, error) {
	r.mu.Lock()
	cached, ok := r.parsed[page.ID]
	r.mu.Unlock()
	if !ok {
		parsed, err := call(r, ctx, "parsed\x00"+page.ID, func() (*parsedPage, error) {
			r.mu.Lock()
			cached, ok := r.parsed[page.ID]
			r.mu.Unlock()
			if ok {
				return cached, nil
			}

			body, err := parseStorage(page.Body.Storage.Value)
			if err != nil {
				return nil, err
			}
			fresh := &parsedPage{body: body, gliffy: GliffyReferences(body, page.ID)}
			r.mu.Lock()
			if cached, ok = r.parsed[page.ID]; ok {
				fresh = cached
			} else {
				r.parsed[page.ID] = fresh
			}
			r.mu.Unlock()
			return fresh, nil
		})
		if err != nil {
			return nil, err
		}
		cached = parsed
	}
	// The cached tree is never modified, so copying it does not need the lock.
	return cloneTree(cached.body), nil
}

// GliffyReferences returns the cross-page Gliffy references of an included page. The page is parsed again
// when its cache entry was already released, so a release by another subtree cannot hide diagrams.
func (r *Resolver) GliffyReferences(page *goconfluence.Content) ([]GliffyReference, error) {
	if r == nil || page == nil {
		return nil, nil
	}
	r.mu.Lock()
	cached, ok := r.parsed[page.ID]
	r.mu.Unlock()
	if ok {
		return cached.gliffy, nil
	}
	body, err := parseStorage(page.Body.Storage.Value)
	if err != nil {
		return nil, fmt.Errorf("parse page %s: %w", page.ID, err)
	}
	return GliffyReferences(body, page.ID), nil
}

// Forget drops the cached pages, parsed trees and title lookups of the given page IDs.
func (r *Resolver) Forget(pageIDs ...string) {
	if r == nil || len(pageIDs) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	forgotten := make(map[string]struct{}, len(pageIDs))
	for _, id := range pageIDs {
		forgotten[id] = struct{}{}
		delete(r.pages, id)
		delete(r.parsed, id)
	}
	for key, id := range r.refs {
		if _, ok := forgotten[id]; ok {
			delete(r.refs, key)
		}
	}
}

func macroName(node *html.Node) string {
	if dom.NodeName(node) != "ac:structured-macro" {
		return ""
	}
	return dom.GetAttributeOr(node, "ac:name", "")
}

func macroParameters(node *html.Node) map[string]string {
	parameters := make(map[string]string)
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if dom.NodeName(child) == "ac:parameter" {
			parameters[dom.GetAttributeOr(child, "ac:name", "")] = strings.TrimSpace(dom.CollectText(child))
		}
	}
	return parameters
}

func parseStorage(content string) (*html.Node, error) {
	doc, err := html.Parse(strings.NewReader(NormalizeHTML(content)))
	if err != nil {
		return nil, fmt.Errorf("parse Confluence storage: %w", err)
	}
	body := findFirstElement(doc, "body")
	if body == nil {
		return nil, errors.New("parsed Confluence storage has no body")
	}
	return body, nil
}

func (r *Resolver) getPage(ctx context.Context, pageID string) (*goconfluence.Content, error) {
	r.mu.Lock()
	page, ok := r.pages[pageID]
	r.mu.Unlock()
	if ok {
		return page, nil
	}
	if r.source == nil {
		return nil, fmt.Errorf("cannot fetch page %q without a Confluence page source", pageID)
	}
	loadedPage, err := call(r, ctx, "page\x00"+pageID, func() (*goconfluence.Content, error) {
		r.mu.Lock()
		if cached, ok := r.pages[pageID]; ok {
			r.mu.Unlock()
			return cached, nil
		}
		r.mu.Unlock()

		page, err := r.source.GetPage(ctx, pageID, false)
		if err != nil {
			return nil, err
		}
		if page == nil || page.ID == "" {
			return nil, fmt.Errorf("fetching page %q returned no content or page ID", pageID)
		}
		r.mu.Lock()
		if existing, ok := r.pages[pageID]; ok {
			page = existing
		} else {
			r.pages[pageID] = page
		}
		r.mu.Unlock()
		return page, nil
	})
	if err != nil {
		return nil, err
	}
	return loadedPage, nil
}

func call[T any](r *Resolver, ctx context.Context, key string, fn func() (T, error)) (T, error) {
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}

	r.mu.Lock()
	if inFlight, ok := r.inFlight[key]; ok {
		r.mu.Unlock()
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-inFlight.done:
			if inFlight.panicked {
				panic(inFlight.panicValue)
			}
			value, ok := inFlight.value.(T)
			if !ok {
				return zero, fmt.Errorf("resolver call %q returned an unexpected result type", key)
			}
			return value, inFlight.err
		}
	}
	if err := ctx.Err(); err != nil {
		r.mu.Unlock()
		return zero, err
	}

	inFlight := &inFlightCall{done: make(chan struct{})}
	r.inFlight[key] = inFlight
	r.mu.Unlock()

	defer func() {
		if panicValue := recover(); panicValue != nil {
			inFlight.panicValue = panicValue
			inFlight.panicked = true
		}
		r.mu.Lock()
		delete(r.inFlight, key)
		close(inFlight.done)
		r.mu.Unlock()
		if inFlight.panicked {
			panic(inFlight.panicValue)
		}
	}()

	value, err := fn()
	inFlight.value, inFlight.err = value, err
	return value, err
}
