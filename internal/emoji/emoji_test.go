package emoji

import "testing"

func TestGet(t *testing.T) {
	for range 8 {
		t.Run("concurrent lookup", func(t *testing.T) {
			t.Parallel()
			if got := Get("1f4af"); got != ":100:" {
				t.Errorf("Get(1f4af) = %q, want :100:", got)
			}
			if got := Get("unknown"); got != ":interrobang:" {
				t.Errorf("Get(unknown) = %q, want :interrobang:", got)
			}
			if emojiJson != nil {
				t.Error("embedded JSON buffer retained after initialization")
			}
		})
	}
}
