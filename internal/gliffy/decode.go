package gliffy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Convert decodes a Gliffy diagram and converts it to a Draw.io graph model.
func Convert(input []byte) (Result, error) {
	version, err := getGliffyVersion(input)
	if err != nil {
		return Result{}, fmt.Errorf("detect Gliffy version: %w", err)
	}
	if strings.HasPrefix(version, "1.") {
		return convertGliffyV1(input)
	}
	if strings.HasPrefix(version, "2.") {
		return convertGliffyV2(input)
	}
	return Result{}, fmt.Errorf("unsupported Gliffy version: %s", version)
}

func convertGliffyV1(input []byte) (Result, error) {
	var diagramv1 diagramV1
	if err := json.Unmarshal(input, &diagramv1); err != nil {
		return Result{}, fmt.Errorf("decode Gliffy diagram: %w", err)
	}
	if diagramv1.Stage.Objects == nil {
		return Result{}, errors.New("decode Gliffy diagram: stage.objects is missing")
	}
	if diagramv1.Stage.Background == "" {
		diagramv1.Stage.Background = "#FFFFFF"
	}
	return convertDiagram(diagramInput{
		objects:         diagramv1.Stage.Objects,
		layers:          diagramv1.Stage.Layers,
		background:      diagramv1.Stage.Background,
		gridOn:          diagramv1.Stage.GridOn,
		drawingGuidesOn: diagramv1.Stage.DrawingGuidesOn,
		resources:       diagramv1.EmbeddedResources.Resources,
	})
}

func convertGliffyV2(input []byte) (Result, error) {
	var diagramv2 diagramV2
	if err := json.Unmarshal(input, &diagramv2); err != nil {
		return Result{}, fmt.Errorf("decode Gliffy diagram: %w", err)
	}
	if len(diagramv2.Pages) == 0 {
		return Result{}, errors.New("decode Gliffy diagram: pages are missing")
	}
	page := &diagramv2.Pages[0]
	for i := range diagramv2.Pages {
		if diagramv2.Pages[i].ID == diagramv2.DefaultPage {
			page = &diagramv2.Pages[i]
			break
		}
	}
	if page.Scene.Objects == nil {
		return Result{}, errors.New("decode Gliffy diagram: page scene.objects is missing")
	}
	if page.Scene.Background == "" {
		page.Scene.Background = "#FFFFFF"
	}
	return convertDiagram(diagramInput{
		objects:         page.Scene.Objects,
		layers:          page.Scene.Layers,
		background:      page.Scene.Background,
		gridOn:          page.Scene.GridOn,
		drawingGuidesOn: page.Scene.DrawingGuidesOn,
		resources:       diagramv2.Resources,
	})
}

func getGliffyVersion(jsonData []byte) (string, error) {
	var envelope struct {
		Version  json.RawMessage `json:"version"`
		Metadata json.RawMessage `json:"metadata"`
	}
	if err := json.Unmarshal(jsonData, &envelope); err != nil {
		return "", err
	}

	metadata := bytes.TrimSpace(envelope.Metadata)
	if len(metadata) > 0 && metadata[0] == '{' {
		var details struct {
			Version json.RawMessage `json:"version"`
		}
		if err := json.Unmarshal(metadata, &details); err != nil {
			return "", err
		}
		if version, ok := decodeJSONString(details.Version); ok {
			return version, nil
		}
		return "1.0", nil
	}

	if version, ok := decodeJSONString(envelope.Version); ok {
		return version, nil
	}
	return "1.0", nil
}

func decodeJSONString(raw json.RawMessage) (string, bool) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", false
	}
	return value, true
}
