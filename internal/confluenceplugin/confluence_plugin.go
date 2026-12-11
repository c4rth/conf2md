package confluenceplugin

import (
	"bytes"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/rs/zerolog"
	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/flavor"
	"github.com/c4rth/conf2md/internal/goconfluence"
)

const (
	leadingHashMarker = "CONF2MDLEADINGHASH"
	endingListMarker  = "CONF2MDENDLIST"
)

type Plugin struct {
	flavor     flavor.Flavor
	resolver   *Resolver
	space      string
	active     map[string]bool
	depth      int
	referenced map[string]bool
	pages      []*goconfluence.Content
	err        error
	logger     zerolog.Logger
}

// Option configures the Confluence plugin.
type Option func(*Plugin)

// WithLogger sets the logger used to report unsupported content. By default the plugin logs nothing.
func WithLogger(logger zerolog.Logger) Option {
	return func(cp *Plugin) { cp.logger = logger }
}

// WithRemoteMacros supplies the page context and source for macros that fetch content.
func WithRemoteMacros(resolver *Resolver, page *goconfluence.Content, defaultSpace string) Option {
	return func(cp *Plugin) {
		cp.resolver = resolver
		cp.space = defaultSpace
		if page == nil {
			return
		}
		if page.Space != nil && page.Space.Key != "" {
			cp.space = page.Space.Key
		}
		cp.active[page.ID] = true
	}
}

// New returns the plugin rendering Confluence nodes for the given
// Markdown flavor ("gfm" or, by default, "pymdownx").
func New(flavorName string, options ...Option) *Plugin {
	cp := &Plugin{
		flavor: flavor.New(flavorName),
		active: make(map[string]bool), referenced: make(map[string]bool),
	}
	for _, option := range options {
		option(cp)
	}
	return cp
}

// Err returns a macro-rendering failure; callers must discard output on error.
func (cp *Plugin) Err() error {
	return cp.err
}

// ReferencedPages returns the pages pulled in through include and excerpt-include macros.
func (cp *Plugin) ReferencedPages() []*goconfluence.Content {
	return cp.pages
}

func (cp *Plugin) referencePage(page *goconfluence.Content) {
	if !cp.referenced[page.ID] {
		cp.referenced[page.ID] = true
		cp.pages = append(cp.pages, page)
	}
}

// Name returns the plugin name.
func (cp *Plugin) Name() string {
	return "confluence"
}

// Init registers the plugin renderers on the converter.
func (cp *Plugin) Init(conv *converter.Converter) error {
	conv.Register.Renderer(cp.handleRender, converter.PriorityEarly)
	conv.Register.TextTransformer(cp.textTransform, converter.PriorityEarly)
	conv.Register.PostRenderer(cp.postRender, converter.PriorityLate)
	return nil
}

// writeString writes s to w.
func writeString(w converter.Writer, s string) {
	_, _ = w.WriteString(s)
}

func (cp *Plugin) handleRender(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	if cp.err != nil {
		return converter.RenderSuccess
	}
	if err := ctx.Err(); err != nil {
		cp.err = err
		return converter.RenderSuccess
	}
	name := dom.NodeName(n)
	cp.logger.Debug().Str("name", name).Msg("handling node")
	switch name {
	case "ac:plain-text-body":
		return cp.renderAcPlainText(ctx, w, n)
	case "ac:rich-text-body":
		return cp.renderAcRichText(ctx, w, n)
	case "ac:emoticon":
		return cp.renderAcEmoticon(ctx, w, n)
	case "ac:link":
		return cp.renderAcLink(ctx, w, n)
	case "ac:image":
		return cp.renderAcImage(ctx, w, n)
	case "ac:inline-comment-marker":
		return cp.renderInlineCommentMarker(ctx, w, n)
	case "ac:task-list":
		return cp.renderAcTaskList(ctx, w, n)
	case "ac:parameter":
		return converter.RenderSuccess
	case "ac:layout", "ac:layout-cell", "ac:layout-section":
		return converter.RenderTryNext
	case "ac:structured-macro":
		return cp.renderAcStructuredMacro(ctx, w, n)
	case "time":
		return cp.renderTime(ctx, w, n)
	case "ol", "ul":
		return cp.renderList(ctx, w, n)
	default:
		if cp.isTextFormatTag(name) {
			return cp.renderTextFormatting(ctx, w, n, name)
		}
		if strings.HasPrefix(name, "ac:adf") {
			return cp.renderAdf(ctx, w, n, name)
		}
		if strings.HasPrefix(name, "ac:") || strings.HasPrefix(name, "ri:") {
			cp.logger.Warn().Str("name", name).Msg("unknown tag type")
			return converter.RenderTryNext
		}
	}
	return converter.RenderTryNext
}

func (cp *Plugin) textTransform(ctx converter.Context, content string) string {
	if strings.HasPrefix(content, "#") {
		content = leadingHashMarker + content[1:]
	}
	return content
}

func (cp *Plugin) postRender(ctx converter.Context, content []byte) []byte {
	content = bytes.ReplaceAll(content, []byte(leadingHashMarker), []byte(`\#`))
	content = bytes.ReplaceAll(content, []byte(endingListMarker), []byte("\n"))
	return content
}
