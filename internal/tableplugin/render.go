package tableplugin

import (
	"strings"
	"unicode/utf8"

	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
	"golang.org/x/net/html"
)

func (t *tablePlugin) renderTable(ctx converter.Context, w converter.Writer, n *html.Node) converter.RenderStatus {
	table := t.collectTableContent(ctx, n)
	if table == nil {
		// Sometimes we just cannot render the table.
		// Either because it is an empty table OR
		// because there are newlines inside the content (which would break the table).
		writeString(w, "\n**************************\n* Unable to render table *\n**************************\n")
		return converter.RenderTryNext
	}

	// Sometimes we pad the cells with extra spaces (e.g. "| text    |").
	// For that we first need to know the maximum width of every column.
	counts := calculateMaxCounts(table.Rows)

	// Sometimes a row contains less cells that another row.
	// We then fill it up with empty cells (e.g. "| text |     |").
	table.Rows = fillUpRows(table.Rows, len(counts))

	// - - - - - - - - - - - - - - - - - - - - - - - - - - //

	writeString(w, "\n\n")
	// - - - Header - - - //
	t.writeRow(w, counts, table.Rows[0])
	writeString(w, "\n")
	t.writeHeaderUnderline(w, table.Alignments, counts)
	writeString(w, "\n")

	// - - - Body - - - //
	for _, cells := range table.Rows[1:] {
		t.writeRow(w, counts, cells)
		writeString(w, "\n")
	}

	// - - - Caption - - - //
	if table.Caption != nil {
		writeString(w, "\n\n")
		write(w, table.Caption)

	}
	// - - - - - - //
	writeString(w, "\n\n")

	return converter.RenderSuccess
}

func getAlignmentFor(alignments []string, index int) string {
	if index > len(alignments)-1 {
		return ""
	}

	return alignments[index]
}
func (t *tablePlugin) writeHeaderUnderline(w converter.Writer, alignments []string, counts []int) {
	for i, maxLength := range counts {
		align := getAlignmentFor(alignments, i)

		isFirstCell := i == 0
		if isFirstCell {
			writeString(w, "|")
		}
		if align == "left" || align == "center" {
			writeString(w, ":")
		} else {
			writeString(w, "-")
		}

		if t.cellPaddingBehavior == CellPaddingBehaviorAligned {
			writeString(w, strings.Repeat("-", maxLength))
		} else {
			writeString(w, "-")
		}

		if align == "right" || align == "center" {
			writeString(w, ":")
		} else {
			writeString(w, "-")
		}
		writeString(w, "|")
	}
}

func (t *tablePlugin) writeRow(w converter.Writer, counts []int, cells [][]byte) {
	for i, cell := range cells {
		isFirstCell := i == 0
		if isFirstCell {
			writeString(w, "|")
		}

		currentCount := utf8.RuneCount(cell)
		filler := counts[i] - currentCount

		if t.cellPaddingBehavior == CellPaddingBehaviorAligned || t.cellPaddingBehavior == CellPaddingBehaviorMinimal {
			writeString(w, " ")
		}

		write(w, cell)

		if t.cellPaddingBehavior == CellPaddingBehaviorAligned && filler > 0 {
			writeString(w, strings.Repeat(" ", filler))
		}

		if t.cellPaddingBehavior == CellPaddingBehaviorAligned || t.cellPaddingBehavior == CellPaddingBehaviorMinimal {
			writeString(w, " ")
		}

		writeString(w, "|")
	}
}
