package confluenceplugin

import (
	"reflect"
	"testing"

	"github.com/c4rth/conf2md/internal/goconfluence"
)

func TestSortPagePropertiesRowsPrecomputesNormalizedKeys(t *testing.T) {
	tests := []struct {
		name        string
		reverseSort bool
		want        []string
	}{
		{name: "ascending", want: []string{"A", "B", "C"}},
		{name: "descending", reverseSort: true, want: []string{"C", "A", "B"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := []pagePropertiesReportRow{
				{
					page:   &goconfluence.Content{Title: "C"},
					values: map[string]string{"Status": "<p>  Beta </p>"},
				},
				{
					page:   &goconfluence.Content{Title: "A"},
					values: map[string]string{"Status": "<div>ALPHA</div>"},
				},
				{
					page:   &goconfluence.Content{Title: "B"},
					values: map[string]string{"Status": "<span> alpha </span>"},
				},
			}

			sortPagePropertiesRows(rows, detailSummaryOptions{
				sortBy:      "Status",
				reverseSort: tt.reverseSort,
			})

			got := make([]string, len(rows))
			for i, row := range rows {
				got[i] = row.page.Title
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("sorted row titles = %v, want %v", got, tt.want)
			}
		})
	}
}
