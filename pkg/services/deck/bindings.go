package deck

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	dal "github.com/alswl/mind-forge/pkg/dal/report"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/report"
)

func readObject(raw []byte, allowed ...string) (map[string]json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("expected a JSON object")
	}
	fields := make(map[string]json.RawMessage)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("expected a field name")
		}
		if _, exists := fields[key]; exists {
			return nil, fmt.Errorf("duplicate field %q", key)
		}
		if len(allowed) != 0 {
			found := false
			for _, name := range allowed {
				found = found || name == key
			}
			if !found {
				return nil, fmt.Errorf("unknown field %q", key)
			}
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		fields[key] = value
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("expected one JSON object")
	}
	return fields, nil
}

func stringField(fields map[string]json.RawMessage, name string) (string, error) {
	if fields[name] == nil {
		return "", fmt.Errorf("missing %q", name)
	}
	var value string
	if err := json.Unmarshal(fields[name], &value); err != nil || strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%q must be a non-empty string", name)
	}
	return value, nil
}

func (b deckBindings) bind(ctx context.Context, payload string) (*report.DeckCall, error) {
	call, err := readObject([]byte(payload), "renderer", "inputs")
	if err != nil {
		return nil, err
	}
	name, err := stringField(call, "renderer")
	if err != nil {
		return nil, err
	}
	implementation, found := b.registry[name]
	switch {
	case !found || !pageIDPattern.MatchString(name):
		return nil, fmt.Errorf("unknown renderer %q", name)
	case implementation != barChart:
		return nil, fmt.Errorf("renderer %q: unsupported registered implementation %q", name, implementation)
	}
	if call["inputs"] == nil {
		return nil, fmt.Errorf("renderer %q: missing inputs", name)
	}
	inputs, err := readObject(call["inputs"], "series", "mark", "caption")
	if err != nil {
		return nil, fmt.Errorf("renderer %q inputs: %w", name, err)
	}
	result := &report.DeckCall{Implementation: implementation}
	for _, input := range []struct {
		name, kind string
		required   bool
	}{
		{"series", "data", true},
		{"mark", "asset", false},
		{"caption", "output", false},
	} {
		raw, found := inputs[input.name]
		if !found && !input.required {
			continue
		}
		if !found {
			return nil, fmt.Errorf("renderer %q: missing input %s", name, input.name)
		}
		fields, err := readObject(raw, input.kind)
		if err == nil {
			var target string
			target, err = stringField(fields, input.kind)
			if err == nil {
				switch input.kind {
				case "data":
					result.Series, err = b.series(target)
				case "asset":
					result.Mark, err = b.mark(target)
				case "output":
					result.Caption, err = b.caption(ctx, target)
				}
				if err != nil {
					err = fmt.Errorf("%s: %w", target, err)
				}
			}
		}
		if err != nil {
			return nil, fmt.Errorf("renderer %q input %s: %w", name, input.name, err)
		}
	}
	return result, nil
}

func (b deckBindings) series(path string) ([]report.DeckRow, error) {
	if err := dal.Local(path); err != nil {
		return nil, err
	}
	clean := filepath.Clean(path)
	if clean == "data" || !isUnder("data", clean) {
		return nil, fmt.Errorf("expected a project data/ path")
	}
	raw, err := b.readWithin("data", strings.TrimPrefix(clean, "data"+string(filepath.Separator)))
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("expected UTF-8 JSON")
	}
	var records []json.RawMessage
	if err := json.Unmarshal(raw, &records); err != nil || len(records) == 0 {
		return nil, fmt.Errorf("expected a non-empty JSON array of label and value rows")
	}
	rows := make([]report.DeckRow, 0, len(records))
	for i, record := range records {
		fields, err := readObject(record, "label", "value")
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		label, err := stringField(fields, "label")
		if err != nil {
			return nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		var value *float64
		if err := json.Unmarshal(fields["value"], &value); err != nil || value == nil {
			return nil, fmt.Errorf("row %d: value must be a finite number", i+1)
		}
		rows = append(rows, report.DeckRow{Label: label, Value: *value})
	}
	return rows, nil
}

func (b deckBindings) mark(path string) (string, error) {
	raw, err := b.readWithin(b.assets, path)
	if err != nil {
		return "", err
	}
	media := http.DetectContentType(raw)
	switch media {
	case "image/png", "image/jpeg":
		if _, _, err := image.DecodeConfig(bytes.NewReader(raw)); err != nil {
			return "", fmt.Errorf("invalid %s: %w", media, err)
		}
	case "image/webp":
		if len(raw) < 20 || string(raw[12:15]) != "VP8" {
			return "", fmt.Errorf("invalid WebP image")
		}
	default:
		return "", fmt.Errorf("unsupported asset media type %s", media)
	}
	return "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func (b deckBindings) caption(ctx context.Context, selector string) (string, error) {
	item, err := content.ResolveOutput(b.repo, b.project, selector)
	if err != nil {
		return "", err
	}
	if isUnder("build", filepath.Clean(item.Path)) {
		return "", fmt.Errorf("caption Output overlaps the build tree")
	}
	sources, err := content.ReadOutputSources(ctx, b.project, item)
	if err != nil {
		return "", err
	}
	blocks := make([]build.Block, 0, len(sources))
	for _, source := range sources {
		blocks = append(blocks, build.Block{Path: source.Path, Content: source.Content})
	}
	body, _, err := build.AssembleBlocks(blocks, false, "")
	_, public, _, _ := markdown.InitialFrontMatter(body)
	return strings.TrimSpace(public), err
}
