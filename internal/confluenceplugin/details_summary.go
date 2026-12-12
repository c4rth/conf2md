package confluenceplugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/net/html"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

const (
	defaultDetailsSummaryLimit = 30
	maxDetailsSummaryLimit     = 3000
	detailsSummaryPageSize     = 100
)

var errDetailsSummaryRequiresConnection = errors.New("detailssummary macro requires a Confluence connection")

type detailSummaryOptions struct {
	cql         string
	id          string
	columns     []string
	titleColumn string
	sortBy      string
	reverseSort bool
	maxResults  int
}

func (r *Resolver) detailsSummary(ctx context.Context, macro *html.Node, space string) (*html.Node, []*goconfluence.Content, error) {
	if r.source == nil {
		return nil, nil, errDetailsSummaryRequiresConnection
	}
	options, err := parseDetailsSummaryOptions(macro)
	if err != nil {
		return nil, nil, err
	}
	rows, pages, err := r.reportRows(ctx, options, space)
	if err != nil {
		return nil, nil, err
	}
	body, err := parseStorage(renderPagePropertiesReport(rows, options))
	return body, pages, err
}

func parseDetailsSummaryOptions(macro *html.Node) (detailSummaryOptions, error) {
	parameters := macroParameters(macro)
	cql := parameters["cql"]
	if cql == "" && parameters["label"] != "" {
		label := strings.ReplaceAll(parameters["label"], `\`, `\\`)
		label = strings.ReplaceAll(label, `"`, `\"`)
		cql = `label = "` + label + `"`
	}
	if cql == "" {
		return detailSummaryOptions{}, errors.New("detailssummary macro does not specify a CQL query or label")
	}

	options := detailSummaryOptions{
		cql:         cql,
		id:          parameters["id"],
		columns:     splitReportColumns(parameters["columns"]),
		titleColumn: parameters["firstcolumn"],
		sortBy:      parameters["sortBy"],
		maxResults:  defaultDetailsSummaryLimit,
	}
	if headings, specified := parameters["headings"]; specified {
		options.columns = splitReportColumns(headings)
	}
	if options.sortBy == "" {
		options.sortBy = "Modified"
	}
	if options.titleColumn == "" {
		options.titleColumn = parameters["title"]
	}
	if options.titleColumn == "" {
		options.titleColumn = "Title"
	}
	if maxResults := parameters["maxResults"]; maxResults != "" {
		limit, err := strconv.Atoi(maxResults)
		if err != nil || limit < 1 || limit > maxDetailsSummaryLimit {
			return detailSummaryOptions{}, fmt.Errorf("detailssummary maxResults must be between 1 and %d", maxDetailsSummaryLimit)
		}
		options.maxResults = limit
	}
	if reverse := parameters["reverseSort"]; reverse != "" {
		reverseSort, err := strconv.ParseBool(reverse)
		if err != nil {
			return detailSummaryOptions{}, fmt.Errorf("invalid detailssummary reverseSort value %q", reverse)
		}
		options.reverseSort = reverseSort
	}
	for _, option := range []string{"showComments", "showLikes"} {
		if enabled, parseErr := strconv.ParseBool(parameters[option]); parseErr == nil && enabled {
			return detailSummaryOptions{}, fmt.Errorf("detailssummary %s is not supported", option)
		}
	}
	return options, nil
}

func splitReportColumns(value string) []string {
	if value == "" {
		return nil
	}
	var result []string
	var column strings.Builder
	quoted := false
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '"':
			if quoted && i+1 < len(value) && value[i+1] == '"' {
				column.WriteByte('"')
				i++
			} else {
				quoted = !quoted
			}
		case ',':
			if quoted {
				column.WriteByte(value[i])
			} else {
				if value := strings.TrimSpace(column.String()); value != "" {
					result = append(result, value)
				}
				column.Reset()
			}
		default:
			column.WriteByte(value[i])
		}
	}
	if value := strings.TrimSpace(column.String()); value != "" {
		result = append(result, value)
	}
	return result
}

func (r *Resolver) reportRows(ctx context.Context, options detailSummaryOptions, spaceKey string) ([]pagePropertiesReportRow, []*goconfluence.Content, error) {
	var rows []pagePropertiesReportRow
	var pages []*goconfluence.Content
	cqlContext := ""
	if spaceKey != "" {
		contextJSON, err := json.Marshal(struct {
			SpaceKey string `json:"spaceKey"`
		}{SpaceKey: spaceKey})
		if err != nil {
			return nil, nil, fmt.Errorf("encode detailssummary CQL context: %w", err)
		}
		cqlContext = string(contextJSON)
	}
	for start := 0; len(rows) < options.maxResults; {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		limit := detailsSummaryPageSize
		results, err := r.source.Search(ctx, goconfluence.SearchQuery{
			CQL:        detailsSummaryCQL(options),
			CQLContext: cqlContext,
			Start:      start,
			Limit:      limit,
			Expand:     []string{"body.storage"},
		})
		if err != nil {
			return nil, nil, fmt.Errorf("search detailssummary pages: %w", err)
		}
		if results == nil || len(results.Results) == 0 {
			break
		}

		for _, result := range results.Results {
			if len(rows) >= options.maxResults {
				break
			}
			if result.Type != "" && result.Type != "page" {
				continue
			}
			page := result.Content
			if page.ID == "" && result.ID == "" {
				return nil, nil, fmt.Errorf("detailssummary search result for %q has no page ID", result.Title)
			}
			if page.ID == "" {
				if result.Body == nil {
					return nil, nil, fmt.Errorf("detailssummary search result for %q has no expanded storage body", result.Title)
				}
				page = goconfluence.Content{
					ID: result.ID, Type: result.Type, Status: result.Status,
					Title: result.Title, Body: *result.Body, Links: result.Links, Metadata: result.Metadata,
				}
			}
			properties, columns, found, err := extractPageProperties(page.Body.Storage.Value, options.id)
			if err != nil {
				return nil, nil, fmt.Errorf("read Page Properties on %q: %w", page.Title, err)
			}
			if found {
				rows = append(rows, pagePropertiesReportRow{page: &page, values: properties, columns: columns})
				pages = append(pages, &page)
			}
		}

		if len(rows) >= options.maxResults {
			break
		}
		start += len(results.Results)
		if results.TotalSize > 0 {
			if start >= results.TotalSize {
				break
			}
		} else if results.Links.Next == "" {
			pageLimit := limit
			if results.Limit > 0 {
				pageLimit = min(pageLimit, results.Limit)
			}
			if len(results.Results) < pageLimit {
				break
			}
		}
	}
	sortPagePropertiesRows(rows, options)
	return rows, pages, nil
}

func detailsSummaryCQL(options detailSummaryOptions) string {
	cql := options.cql
	if !strings.EqualFold(options.sortBy, "modified") || strings.Contains(strings.ToLower(cql), "order by") {
		return cql
	}
	direction := "DESC"
	if options.reverseSort {
		direction = "ASC"
	}
	return cql + " ORDER BY lastmodified " + direction
}
