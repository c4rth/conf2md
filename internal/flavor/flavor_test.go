package flavor

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Flavor
		wantErr bool
	}{
		{name: "empty defaults to pymdownx", input: "", want: pymdownx{}},
		{name: "pymdownx", input: MarkdownPymdownx, want: pymdownx{}},
		{name: "gfm", input: MarkdownGFM, want: gfm{}},
		{name: "unknown", input: "html", wantErr: true},
		{name: "not normalized", input: "GFM", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Errorf("Parse(%q) = %T, %v; want %T, error %t", tt.input, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestCapitalize(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty", input: "", want: ""},
		{name: "ascii", input: "title", want: "Title"},
		{name: "latin rune", input: "éclair", want: "Éclair"},
		{name: "greek rune", input: "π value", want: "Π value"},
		{name: "invalid leading byte", input: string([]byte{0xff, 'a'}), want: string([]byte{0xff, 'a'})},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := capitalize(tt.input); got != tt.want {
				t.Errorf("capitalize(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
