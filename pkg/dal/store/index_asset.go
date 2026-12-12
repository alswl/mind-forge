package store

import (
	"fmt"
	"path"
	"slices"

	"github.com/alswl/mind-forge/pkg/common/model"
	"go.yaml.in/yaml/v3"
)

// RenameAsset changes the selected registration in its original YAML shape.
// Only destination registrations explicitly selected for replacement are removed.
func (index *IndexDocument) RenameAsset(selected int, name, target string, replaced []int) ([]byte, error) {
	root := index.document.Root.Content[0]
	i := len(root.Content) - 2
	for i >= 0 && root.Content[i].Value != "assets" {
		i -= 2
	}
	if i < 0 || index.Value.Assets == nil {
		return nil, fmt.Errorf("asset registrations missing from index")
	}
	section, err := model.CloneAuthoredYAML(root.Content[i+1])
	if err != nil {
		return nil, err
	}
	stride := 1
	switch section.Kind {
	case yaml.MappingNode:
		stride = 2
	case yaml.SequenceNode:
	default:
		return nil, fmt.Errorf("asset registrations must be a mapping or sequence")
	}
	if len(section.Content) != stride*len(*index.Value.Assets) {
		return nil, fmt.Errorf("asset registrations contain ambiguous YAML entries")
	}
	// Expand aliases per edited entry so a registration sharing a value is
	// independent of the selected registration.
	offset := stride*selected + stride - 1
	entry, err := model.CloneAuthoredYAML(section.Content[offset])
	if err != nil {
		return nil, err
	}
	if entry.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("selected asset registration must be a mapping")
	}
	setAssetText(entry, "name", name)
	setAssetText(entry, "path", target)
	section.Content[offset] = entry
	if stride == 2 {
		key := *section.Content[offset-1]
		key.Value = name
		section.Content[offset-1] = &key
	}
	kept := make([]*yaml.Node, 0, len(section.Content))
	keys := map[string]bool{}
	for position := 0; position < len(section.Content); position += stride {
		if slices.Contains(replaced, position/stride) {
			continue
		}
		if stride == 2 {
			key := section.Content[position].Value
			if keys[key] {
				return nil, fmt.Errorf("asset registration key %q is already in use", key)
			}
			keys[key] = true
		}
		kept = append(kept, section.Content[position:position+stride]...)
	}
	section.Content = kept
	rendered, err := encodeIndexBlock(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{root.Content[i], section}}, true)
	if err != nil {
		return nil, err
	}
	raw, err := index.document.ReplaceProtectedSection("assets", rendered)
	if err != nil {
		return nil, err
	}
	verified, err := DecodeIndex(raw, "mind-index.yaml", false)
	if err != nil {
		return nil, err
	}
	if verified.Value.Assets == nil || len(*verified.Value.Assets) != len(*index.Value.Assets)-len(replaced) {
		return nil, fmt.Errorf("asset registration changed shape during rename")
	}
	for _, item := range *verified.Value.Assets {
		if item.Name == name && path.Clean(item.Path) == target {
			return raw, nil
		}
	}
	return nil, fmt.Errorf("renamed asset registration could not be read back")
}

func setAssetText(entry *yaml.Node, key, value string) {
	for i := len(entry.Content) - 2; i >= 0; i -= 2 {
		if entry.Content[i].Value == key {
			node := *entry.Content[i+1]
			node.Kind, node.Tag, node.Value, node.Content = yaml.ScalarNode, "!!str", value, nil
			entry.Content[i+1] = &node
			return
		}
	}
	entry.Content = append(entry.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}
