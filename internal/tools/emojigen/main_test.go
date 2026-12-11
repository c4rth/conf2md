package main

import (
	"bytes"
	"testing"
)

func TestExtractEmojiDict(t *testing.T) {
	source := []byte("header\nemoji = {\n  \":100:\": {\"unicode\": \"1f4af\"}\n}\ntrailer")

	got, err := extractEmojiDict(source)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("{\n  \":100:\": {\"unicode\": \"1f4af\"}\n}")
	if !bytes.Equal(got, want) {
		t.Fatalf("extractEmojiDict() = %q, want %q", got, want)
	}
}

func TestExtractEmojiDictMissingMarkers(t *testing.T) {
	for _, tt := range []struct {
		name   string
		source string
	}{
		{name: "missing dictionary", source: "no emoji assignment"},
		{name: "missing closing brace", source: "\nemoji = {\n  \"x\": 1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := extractEmojiDict([]byte(tt.source)); err == nil {
				t.Fatal("extractEmojiDict() error = nil, want an error")
			}
		})
	}
}

func TestBuildEmojiMap(t *testing.T) {
	dictionary := []byte(`{":100:":{"unicode":"1f4af"},"empty":{"unicode":""}}`)

	got, count, err := buildEmojiMap(dictionary)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("buildEmojiMap() count = %d, want 2", count)
	}
	if want := []byte(`{"1f4af":":100:"}`); !bytes.Equal(got, want) {
		t.Fatalf("buildEmojiMap() = %s, want %s", got, want)
	}
}

func TestBuildEmojiMapRejectsUnexpectedDictionary(t *testing.T) {
	for _, tt := range []struct {
		name       string
		dictionary string
	}{
		{name: "invalid JSON", dictionary: "not JSON"},
		{name: "missing validation entry", dictionary: `{"other":{"unicode":"1f4af"}}`},
		{name: "unexpected validation value", dictionary: `{":100:":{"unicode":"wrong"}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, _, err := buildEmojiMap([]byte(tt.dictionary)); err == nil {
				t.Fatal("buildEmojiMap() error = nil, want an error")
			}
		})
	}
}
