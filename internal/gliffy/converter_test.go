package gliffy

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestGetGliffyVersion(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "version at root",
			input: `{"version":"2.0"}`,
			want:  "2.0",
		},
		{
			name:  "metadata version takes precedence",
			input: `{"version":"1.0","metadata":{"version":"2.1"}}`,
			want:  "2.1",
		},
		{
			name:  "metadata object without string version uses default",
			input: `{"version":"2.0","metadata":{"version":2}}`,
			want:  "1.0",
		},
		{
			name:  "non-object metadata uses root version",
			input: `{"version":"2.0","metadata":null}`,
			want:  "2.0",
		},
		{
			name:  "missing version uses default",
			input: `{"metadata":{"title":"diagram"}}`,
			want:  "1.0",
		},
		{
			name:  "empty string metadata version is preserved",
			input: `{"metadata":{"version":""}}`,
			want:  "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getGliffyVersion([]byte(tt.input))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("getGliffyVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestConvertGliffyV2UsesDefaultPage(t *testing.T) {
	input := []byte(`{
		"version":"2.0",
		"defaultPage":"selected",
		"pages":[
			{"id":"other","scene":{"background":"#111111","objects":[]}},
			{"id":"selected","scene":{
				"background":"#222222",
				"gridOn":true,
				"drawingGuidesOn":true,
				"objects":[{
					"id":"node",
					"width":20,
					"height":10,
					"graphic":{"type":"Shape","Shape":{"strokeColor":"#000000","fillColor":"#FFFFFF"}}
				}]
			}}
		]
	}`)

	result, err := Convert(input)
	if err != nil {
		t.Fatal(err)
	}

	var model MxGraphModel
	if err := xml.Unmarshal(result.XML, &model); err != nil {
		t.Fatal(err)
	}
	if model.Background != "#222222" || model.Grid != "1" || model.Guides != "1" {
		t.Errorf("unexpected converted scene settings: %+v", model)
	}
	if len(model.Root.Cells) != 3 {
		t.Errorf("unexpected converted cells: %+v", model.Root.Cells)
		return
	}
	if cell := model.Root.Cells[2]; cell.ID != "2" || cell.Parent != "1" || cell.Vertex != "1" {
		t.Errorf("unexpected converted object cell: %+v", cell)
	}
}

func TestEncodeCellReportsIDOnWriteFailure(t *testing.T) {
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	cell := MxCell{ID: "node-7", UserObject: &MxUserObject{Label: strings.Repeat("x", 8192)}}
	err := xml.NewEncoder(w).Encode(cell)
	if !errors.Is(err, io.ErrClosedPipe) || !strings.Contains(err.Error(), `mxCell "node-7"`) {
		t.Errorf("Encode() error = %v, want cell ID and underlying write error", err)
	}
}
