package confluenceplugin

import (
	"cmp"
	stdhtml "html"
	"slices"
	"strings"

	"github.com/JohannesKaufmann/dom"
	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

type pagePropertiesReportRow struct {
	page    *goconfluence.Content
	values  map[string]string
	columns []string
}

func extractPageProperties(content, wantedID string) (map[string]string, []string, bool, error) {
	properties := make(map[string]string)
	var columns []string
	doc, err := parseStorage(content)
	if err != nil {
		return nil, nil, false, err
	}
	for macro := range doc.Descendants() {
		if macroName(macro) != "details" {
			continue
		}
		id := macroParameters(macro)["id"]
		if wantedID != "" && id != wantedID {
			continue
		}
		table := findFirstElement(macro, "table")
		if table == nil {
			continue
		}
		for _, row := range tableRows(table) {
			cells := directTableCells(row)
			if len(cells) < 2 {
				continue
			}
			key := strings.Join(strings.Fields(dom.CollectText(cells[0])), " ")
			if key == "" {
				continue
			}
			if _, exists := properties[key]; exists {
				continue
			}
			value, err := innerHTML(cells[1])
			if err != nil {
				return nil, nil, false, err
			}
			properties[key] = value
			columns = append(columns, key)
		}
	}
	return properties, columns, len(properties) > 0, nil
}

func tableRows(table *html.Node) []*html.Node {
	var rows []*html.Node
	var visit func(*html.Node)
	visit = func(node *html.Node) {
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if dom.NodeName(child) == "table" {
				continue
			}
			if dom.NodeName(child) == "tr" {
				rows = append(rows, child)
				continue
			}
			visit(child)
		}
	}
	visit(table)
	return rows
}

func directTableCells(row *html.Node) []*html.Node {
	var cells []*html.Node
	for child := row.FirstChild; child != nil; child = child.NextSibling {
		if dom.NodeName(child) == "td" || dom.NodeName(child) == "th" {
			cells = append(cells, child)
		}
	}
	return cells
}

func sortPagePropertiesRows(rows []pagePropertiesReportRow, options detailSummaryOptions) {
	if options.sortBy == "" || strings.EqualFold(options.sortBy, "modified") {
		return
	}
	type sortableRow struct {
		row pagePropertiesReportRow
		key string
	}
	sortableRows := make([]sortableRow, len(rows))
	for i, row := range rows {
		sortableRows[i] = sortableRow{row: row, key: reportSortValue(row, options)}
	}
	slices.SortStableFunc(sortableRows, func(left, right sortableRow) int {
		if options.reverseSort {
			return cmp.Compare(right.key, left.key)
		}
		return cmp.Compare(left.key, right.key)
	})
	for i, row := range sortableRows {
		rows[i] = row.row
	}
}

func reportSortValue(row pagePropertiesReportRow, options detailSummaryOptions) string {
	if options.sortBy == options.titleColumn || strings.EqualFold(options.sortBy, "title") {
		return strings.ToLower(row.page.Title)
	}
	return strings.ToLower(strings.Join(strings.Fields(textContent(row.values[options.sortBy])), " "))
}

func textContent(content string) string {
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return content
	}
	return dom.CollectText(doc)
}

func renderPagePropertiesReport(rows []pagePropertiesReportRow, options detailSummaryOptions) string {
	columns := options.columns
	if len(columns) == 0 {
		seen := make(map[string]bool)
		for _, row := range rows {
			for _, key := range row.columns {
				if !seen[key] {
					columns = append(columns, key)
					seen[key] = true
				}
			}
		}
	}

	var output strings.Builder
	output.WriteString("<table><thead><tr><th>")
	output.WriteString(stdhtml.EscapeString(options.titleColumn))
	output.WriteString("</th>")
	for _, column := range columns {
		output.WriteString("<th>")
		output.WriteString(stdhtml.EscapeString(column))
		output.WriteString("</th>")
	}
	output.WriteString("</tr></thead><tbody>")
	for _, row := range rows {
		output.WriteString("<tr><td><ac:link><ri:page ri:content-title=\"")
		output.WriteString(stdhtml.EscapeString(row.page.Title))
		output.WriteString("\"/><ac:plain-text-link-body>")
		output.WriteString(stdhtml.EscapeString(row.page.Title))
		output.WriteString("</ac:plain-text-link-body></ac:link></td>")
		for _, column := range columns {
			output.WriteString("<td>")
			output.WriteString(row.values[column])
			output.WriteString("</td>")
		}
		output.WriteString("</tr>")
	}
	output.WriteString("</tbody></table>")
	return output.String()
}
