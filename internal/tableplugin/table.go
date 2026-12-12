package tableplugin

import (
	"fmt"

	"github.com/JohannesKaufmann/dom"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"github.com/rs/zerolog"
	"golang.org/x/net/html"
)

// Option configures the table plugin.
type Option func(p *tablePlugin) error

// SpanCellBehavior selects how merged cells are rendered.
type SpanCellBehavior string

const (
	// SpanBehaviorEmpty renders an empty cell.
	SpanBehaviorEmpty SpanCellBehavior = "empty"
	// SpanBehaviorMirror renders the same content as the original cell.
	SpanBehaviorMirror SpanCellBehavior = "mirror"
)

// NewlineBehavior selects how newlines inside cells are rendered.
type NewlineBehavior string

const (
	// NewlineBehaviorSkip skips tables with newlines in cells (default).
	NewlineBehaviorSkip NewlineBehavior = "skip"
	// NewlineBehaviorPreserve preserves newlines in cells.
	NewlineBehaviorPreserve NewlineBehavior = "preserve"
)

// WithNewlineBehavior configures how to handle newlines in table cells.
// When set to NewlineBehaviorSkip (default), tables with newlines in cells are skipped.
// When set to NewlineBehaviorPreserve, newlines are preserved in cells.
//
// Markdown tables don't support multiline content by default, so this provides a workaround to still convert tables with newlines.
func WithNewlineBehavior(behavior NewlineBehavior) Option {
	return func(p *tablePlugin) error {
		switch behavior {
		case "":
			// Allow empty string to default to Skip
			return nil

		case NewlineBehaviorSkip, NewlineBehaviorPreserve:
			p.newlineBehavior = behavior
			return nil

		default:
			return fmt.Errorf("unknown value %q for newline behavior", behavior)
		}
	}
}

// CellPaddingBehavior selects how cell contents are padded.
type CellPaddingBehavior string

const (
	// CellPaddingBehaviorAligned adds visual padding to cells to make each column equal width (default).
	CellPaddingBehaviorAligned CellPaddingBehavior = "aligned"
	// CellPaddingBehaviorMinimal keeps a very small amount of padding to balance table readability while also reducing character count.
	CellPaddingBehaviorMinimal CellPaddingBehavior = "minimal"
	// CellPaddingBehaviorNone refrains from adding the padding to the cells.
	CellPaddingBehaviorNone CellPaddingBehavior = "none"
)

// WithCellPaddingBehavior configures how to handle padding in table cells.
// When set to "aligned" (default), every cell's text is padded to the width of the largest cell in its column.
// When set to "minimal", every cell gets a space at the beginning and end of the cell for some minimal padding.
// When set to "none", no extra padding is applied to cells.
func WithCellPaddingBehavior(behavior CellPaddingBehavior) Option {
	return func(p *tablePlugin) error {
		switch behavior {
		case "":
			// Allow empty string to default to "aligned"
			p.cellPaddingBehavior = CellPaddingBehaviorAligned
			return nil

		case CellPaddingBehaviorAligned, CellPaddingBehaviorMinimal, CellPaddingBehaviorNone:
			p.cellPaddingBehavior = behavior
			return nil

		default:
			return fmt.Errorf("unknown value %q for cell padding behavior", behavior)
		}
	}
}

type tablePlugin struct {
	err error

	spanCellBehavior          SpanCellBehavior
	newlineBehavior           NewlineBehavior
	skipEmptyRows             bool
	promoteFirstRowToHeader   bool
	convertPresentationTables bool
	cellPaddingBehavior       CellPaddingBehavior
	logger                    zerolog.Logger
}

// WithLogger sets the logger used to report tables that cannot be rendered. By default the plugin logs nothing.
func WithLogger(logger zerolog.Logger) Option {
	return func(p *tablePlugin) error {
		p.logger = logger
		return nil
	}
}

// New returns the table converter plugin.
func New(opts ...Option) converter.Plugin {
	plugin := &tablePlugin{
		cellPaddingBehavior: CellPaddingBehaviorAligned,
	}
	for _, opt := range opts {
		err := opt(plugin)
		if err != nil {
			plugin.err = err
			break
		}
	}
	return plugin
}

// Name returns the plugin name.
func (t *tablePlugin) Name() string {
	return "table"
}

// Init registers the table renderer on the converter.
func (t *tablePlugin) Init(conv *converter.Converter) error {
	if t.err != nil {
		// Any error raised from the option func
		return t.err
	}

	conv.Register.EscapedChar('|')

	conv.Register.Renderer(t.handleRender, converter.PriorityStandard)

	return nil
}

func (t *tablePlugin) handleRender(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	name := dom.NodeName(n)

	switch name {
	case "table":
		return t.renderTable(ctx, w, n)

	case "tr":
		// Normally, when the "table" gets rendered we do NOT go into this case.
		// But as a fallback we separate the rows through newlines.
		return t.renderFallbackRow(ctx, w, n)

	}

	return converter.RenderTryNext
}

func (t *tablePlugin) renderFallbackRow(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	writeString(w, "\n\n")
	ctx.RenderChildNodes(ctx, w, n)
	writeString(w, "\n\n")
	return converter.RenderSuccess
}

// writeString writes s to w.
func writeString(w converter.Writer, s string) {
	_, _ = w.WriteString(s)
}

// write writes b to w.
func write(w converter.Writer, b []byte) {
	_, _ = w.Write(b)
}
