package emoji

import (
	_ "embed"
	"encoding/json"
	"sync"
)

//go:embed emoji.json
var emojiJSON []byte

// emojis decodes the embedded list on first use. The data is embedded, so a decoding failure
// is a build defect that TestGet catches, and it panics rather than hiding missing emojis.
var emojis = sync.OnceValue(func() map[string]string {
	m := make(map[string]string)
	if err := json.Unmarshal(emojiJSON, &m); err != nil {
		panic("emoji: invalid embedded emoji.json: " + err.Error())
	}
	emojiJSON = nil
	return m
})

// Get returns the pymdownx emoji shortcode for a Confluence emoji id.
func Get(id string) (string, bool) {
	shortcode, ok := emojis()[id]
	return shortcode, ok
}
