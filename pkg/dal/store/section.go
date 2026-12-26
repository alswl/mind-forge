package store

import (
	"bytes"
	"fmt"

	"github.com/alswl/mind-forge/pkg/common/model"
	"go.yaml.in/yaml/v3"
)

func replaceProtectedSection(raw []byte, section string, rendered []byte) ([]byte, error) {
	result, _, err := replaceIndexSectionTracked(raw, section, rendered)
	return result, err
}

func replaceIndexSectionTracked(raw []byte, section string, rendered []byte) ([]byte, []string, error) {
	document, err := ParseYAML(raw)
	if err != nil {
		return nil, nil, err
	}
	if len(document.Root.Content) == 0 || document.Root.Content[0].Kind != yaml.MappingNode {
		if len(rendered) == 0 {
			return raw, nil, nil
		}
		return insertSection(raw, rendered), []string{section}, nil
	}
	root := document.Root.Content[0]
	anchors := map[string]bool{}
	var collect func(*yaml.Node)
	collect = func(node *yaml.Node) {
		if node == nil {
			return
		}
		if node.Anchor != "" {
			anchors[node.Anchor] = true
		}
		for _, child := range node.Content {
			collect(child)
		}
	}
	var refers func(*yaml.Node) bool
	refers = func(node *yaml.Node) bool {
		if node.Kind == yaml.AliasNode && anchors[node.Value] {
			return true
		}
		for _, child := range node.Content {
			if refers(child) {
				return true
			}
		}
		return false
	}
	present := false
	for i := 0; i < len(root.Content); i += 2 {
		if sectionName(root.Content[i]) == section {
			present = true
			collect(root.Content[i])
			collect(root.Content[i+1])
		}
	}
	if !present && len(rendered) == 0 {
		return raw, nil, nil
	}
	updates := map[string]*yaml.Node{}
	for changed := true; changed; {
		changed = false
		for i := 0; i < len(root.Content); i += 2 {
			key, node := root.Content[i], root.Content[i+1]
			name := sectionName(key)
			if name == section || updates[name] != nil || !(refers(key) || refers(node)) {
				continue
			}
			updates[name], err = model.CloneAuthoredYAML(node)
			if err != nil {
				return nil, nil, err
			}
			collect(key)
			collect(node)
			changed = true
		}
	}
	blocks := map[string][]byte{section: rendered}
	names := []string{section}
	for name, node := range updates {
		block, err := yaml.Marshal(map[string]any{name: node})
		if err != nil {
			return nil, nil, err
		}
		blocks[name] = block
		names = append(names, name)
	}
	spans, ok := document.blockSpans()
	crlf := bytes.Contains(raw, []byte("\r\n"))
	if !ok {
		expanded, err := model.CloneAuthoredYAML(root)
		if err != nil {
			return nil, nil, err
		}
		replacements := map[string]*yaml.Node{}
		for name, block := range blocks {
			if len(block) == 0 {
				replacements[name] = nil
				continue
			}
			doc, err := ParseYAML(block)
			if err != nil {
				return nil, nil, err
			}
			if len(doc.Root.Content) != 1 || doc.Root.Content[0].Kind != yaml.MappingNode ||
				len(doc.Root.Content[0].Content) != 2 || doc.Root.Content[0].Content[0].Value != name {
				return nil, nil, fmt.Errorf("expected a YAML mapping for section %q", name)
			}
			replacements[name] = doc.Root.Content[0].Content[1]
		}
		content := []*yaml.Node{}
		seen := map[string]bool{}
		for i := 0; i < len(expanded.Content); i += 2 {
			key, value := expanded.Content[i], expanded.Content[i+1]
			if replacement, changed := replacements[key.Value]; changed {
				if replacement == nil || seen[key.Value] {
					continue
				}
				value = replacement
				seen[key.Value] = true
			}
			content = append(content, key, value)
		}
		for _, name := range names {
			if !seen[name] && replacements[name] != nil {
				content = append(content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, replacements[name])
			}
		}
		expanded.Content = content
		result, err := yaml.Marshal(expanded)
		if crlf {
			result = bytes.ReplaceAll(result, []byte("\n"), []byte("\r\n"))
		}
		if err != nil || bytes.Equal(raw, result) {
			return result, nil, err
		}
		// The existing fallback emits the whole root mapping.
		for i := 0; i < len(root.Content); i += 2 {
			names = append(names, sectionName(root.Content[i]))
		}
		return result, names, nil
	}
	if crlf {
		for name, block := range blocks {
			if !bytes.Contains(block, []byte("\r\n")) {
				blocks[name] = bytes.ReplaceAll(block, []byte("\n"), []byte("\r\n"))
			}
		}
	}
	if !present {
		return insertSection(raw, blocks[section]), []string{section}, nil
	}
	result, rewritten := spliceSections(raw, spans, blocks)
	return result, rewritten, nil
}
