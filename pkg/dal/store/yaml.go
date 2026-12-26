package store

import (
	"bytes"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// Document retains the original text because decoding and re-encoding a YAML
// node changes quoting, comments and indentation outside the edited section.
type Document struct {
	raw  []byte
	Root yaml.Node
}

func ParseYAML(raw []byte) (*Document, error) {
	document := &Document{raw: bytes.Clone(raw)}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	if err := decoder.Decode(&document.Root); err != nil && err != io.EOF {
		return nil, err
	}
	var next yaml.Node
	if err := decoder.Decode(&next); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("expected one YAML document")
	}
	return document, nil
}

func (d *Document) Bytes() []byte {
	return bytes.Clone(d.raw)
}

func (d *Document) Decode(value any) error {
	return d.Root.Decode(value)
}

func (d *Document) DecodeMapping(value any) error {
	if len(d.Root.Content) != 1 || d.Root.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("expected a YAML mapping")
	}
	return d.Decode(value)
}

func (d *Document) Section(key string) ([]byte, bool) {
	start, end, exists := d.topLevelSpan(key)
	if !exists {
		return nil, false
	}
	return bytes.Clone(d.raw[start:end]), true
}

// ReplaceSection keeps the original bytes if the edit cannot be rendered.
// Writers should use ReplaceProtectedSection so they can report the error.
func (d *Document) ReplaceSection(key string, rendered []byte) []byte {
	updated, err := d.ReplaceProtectedSection(key, rendered)
	if err != nil {
		return d.Bytes()
	}
	return updated
}

// ReplaceProtectedSection materializes surviving aliases that depend on an
// anchor in the replaced section before that anchor is removed.
func (d *Document) ReplaceProtectedSection(key string, rendered []byte) ([]byte, error) {
	return replaceProtectedSection(d.raw, key, rendered)
}
