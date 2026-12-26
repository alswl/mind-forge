package store

import (
	"bytes"
	"maps"
	"slices"

	"go.yaml.in/yaml/v3"
)

type sectionSpan struct {
	name       string
	start, end int
}

// Alias nodes store the anchor's name in Value. The referenced scalar
// determines which section the key denotes.
func sectionName(key *yaml.Node) string {
	if key.Kind == yaml.AliasNode {
		return key.Alias.Value
	}
	return key.Value
}

// A YAML document end marker starts at column one and must be separated
// from what follows. In particular, "...custom" can be a mapping key.
func documentEnd(raw []byte) int {
	offset := 0
	for line := range bytes.Lines(raw) {
		if bytes.HasPrefix(line, []byte("...")) && (len(line) == 3 || bytes.IndexByte([]byte(" \t\r\n"), line[3]) >= 0) {
			return offset
		}
		offset += len(line)
	}
	return offset
}

// Use the parser's top-level keys as boundaries. An unindented sequence
// belongs to its field, whereas a key such as "-custom" starts a new field.
func (d *Document) blockSpans() ([]sectionSpan, bool) {
	if len(d.Root.Content) == 0 {
		return nil, true
	}
	root := d.Root.Content[0]
	if root.Kind != yaml.MappingNode || root.Style&yaml.FlowStyle != 0 {
		return nil, false
	}
	spans := make([]sectionSpan, 0, len(root.Content)/2)
	lineNo, offset, next := 0, 0, 0
	for line := range bytes.Lines(d.raw[:documentEnd(d.raw)]) {
		lineNo++
		if next < len(root.Content) && root.Content[next].Line == lineNo {
			key := root.Content[next]
			if key.Column != 1 {
				return nil, false
			}
			spans = append(spans, sectionSpan{name: sectionName(key), start: offset})
			next += 2
		}
		offset += len(line)
		// Blank lines and comments before the next key stay with the document.
		if len(spans) > 0 && line[0] != '#' && len(bytes.TrimSpace(line)) != 0 {
			spans[len(spans)-1].end = offset
		}
	}
	return spans, next == len(root.Content)
}

func (d *Document) topLevelSpan(key string) (int, int, bool) {
	spans, ok := d.blockSpans()
	if ok {
		for _, span := range spans {
			if span.name == key {
				return span.start, span.end, true
			}
		}
	}
	return 0, 0, false
}

func insertSection(raw, rendered []byte) []byte {
	end := documentEnd(raw)
	result := bytes.Clone(raw[:end])
	if end != 0 && raw[end-1] != '\n' {
		if bytes.Contains(raw, []byte("\r\n")) {
			result = append(result, '\r')
		}
		result = append(result, '\n')
	}
	result = append(result, rendered...)
	return append(result, raw[end:]...)
}

func spliceSections(raw []byte, spans []sectionSpan, blocks map[string][]byte) ([]byte, []string) {
	// Resolve all replacements against the same parse, before removing anchors.
	// Only the last occurrence of a duplicate receives the replacement.
	last := make(map[string]int)
	for i, span := range spans {
		last[span.name] = i
	}
	changed := map[string]bool{}
	result := make([]byte, 0, len(raw))
	cursor := 0
	for i, span := range spans {
		block, replace := blocks[span.name]
		if !replace {
			continue
		}
		if i != last[span.name] {
			block = nil
		}
		if !bytes.Equal(raw[span.start:span.end], block) {
			changed[span.name] = true
			result = append(result, raw[cursor:span.start]...)
			result = append(result, block...)
			cursor = span.end
		}
	}
	result = append(result, raw[cursor:]...)
	return result, slices.Sorted(maps.Keys(changed))
}
