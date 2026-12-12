package emoji

import "testing"

func TestGet(t *testing.T) {
	for range 8 {
		t.Run("concurrent lookup", func(t *testing.T) {
			t.Parallel()
			if got, ok := Get("1f4af"); !ok || got != ":100:" {
				t.Errorf("Get(1f4af) = %q, %v, want :100:, true", got, ok)
			}
			if got, ok := Get("unknown"); ok {
				t.Errorf("Get(unknown) = %q, true, want not found", got)
			}
			if emojiJSON != nil {
				t.Error("embedded JSON buffer retained after initialization")
			}
		})
	}
}
