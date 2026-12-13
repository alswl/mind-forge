package markdown

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// ParseFrontMatter decodes a complete opening YAML mapping. A nil map means
// there is no front matter. An empty mapping means the delimiters are present.
func ParseFrontMatter(source string) (map[string]any, error) {
	front, _, _, ok := InitialFrontMatter(source)
	if !ok {
		return nil, nil
	}
	decoder := yaml.NewDecoder(strings.NewReader(front))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return map[string]any{}, nil
		}
		return nil, fmt.Errorf("invalid YAML front matter: %w", err)
	}
	var trailing yaml.Node
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("invalid YAML front matter: %w", err)
		}
		return nil, fmt.Errorf("YAML front matter must contain a single document")
	}
	var decoded any
	if err := document.Decode(&decoded); err != nil {
		return nil, fmt.Errorf("invalid YAML front matter: %w", err)
	}
	fields, ok := decoded.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("YAML front matter must be a mapping with string keys")
	}
	if _, err := json.Marshal(fields); err != nil {
		return nil, fmt.Errorf("YAML front matter must use string mapping keys and JSON-compatible values: %w", err)
	}
	return fields, nil
}
