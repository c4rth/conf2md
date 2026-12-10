package flavor

import "testing"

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
