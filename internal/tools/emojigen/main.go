package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

const emojiDBURL = "https://raw.githubusercontent.com/facelessuser/pymdown-extensions/main/pymdownx/emoji1_db.py"

type emojiData struct {
	Unicode string `json:"unicode"`
}

func main() {
	output := flag.String("output", "emoji.json", "path for the generated emoji map")
	flag.Parse()

	if err := generate(*output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(outputPath string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	source, err := fetchEmojiDB(ctx, emojiDBURL)
	if err != nil {
		return err
	}
	dictionary, err := extractEmojiDict(source)
	if err != nil {
		return err
	}
	emojiMap, count, err := buildEmojiMap(dictionary)
	if err != nil {
		return err
	}
	if err := os.WriteFile(outputPath, emojiMap, 0o644); err != nil {
		return fmt.Errorf("write generated emoji map %q: %w", outputPath, err)
	}
	fmt.Printf("wrote %d emojis to %s\n", count, outputPath)
	return nil
}

func fetchEmojiDB(ctx context.Context, sourceURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, sourceURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create emoji database request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download emoji database: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download emoji database: %s", resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read emoji database response: %w", err)
	}
	return data, nil
}

func extractEmojiDict(source []byte) ([]byte, error) {
	const startMarker = "\nemoji = "
	start := bytes.Index(source, []byte(startMarker))
	if start < 0 {
		return nil, errors.New("emoji dictionary not found")
	}
	start += len(startMarker)
	end := bytes.Index(source[start:], []byte("\n}"))
	if end < 0 {
		return nil, errors.New("end of emoji dictionary not found")
	}
	return source[start : start+end+len("\n}")], nil
}

func buildEmojiMap(dictionary []byte) ([]byte, int, error) {
	var emojis map[string]emojiData
	if err := json.Unmarshal(dictionary, &emojis); err != nil {
		return nil, 0, fmt.Errorf("decode emoji dictionary: %w", err)
	}
	if len(emojis) == 0 || emojis[":100:"].Unicode != "1f4af" {
		return nil, 0, fmt.Errorf("emoji dictionary has unexpected content (%d entries)", len(emojis))
	}
	emojiMap := make(map[string]string, len(emojis))
	for key, data := range emojis {
		if data.Unicode != "" {
			emojiMap[data.Unicode] = key
		}
	}
	data, err := json.Marshal(emojiMap)
	if err != nil {
		return nil, 0, fmt.Errorf("encode emoji map: %w", err)
	}
	return data, len(emojis), nil
}
