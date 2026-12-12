package store

import (
	"fmt"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"go.yaml.in/yaml/v3"
)

// RenderArticleUpdate edits a single indexed record without re-keying the
// articles section or discarding fields absent from the typed article.
func (index *IndexDocument) RenderArticleUpdate(position int, title, status *string, timestamp string) ([]byte, error) {
	if index.Value.Articles == nil || position < 0 || position >= len(*index.Value.Articles) {
		return nil, fmt.Errorf("indexed article record %d is missing", position)
	}
	for _, duplicate := range index.duplicates {
		if duplicate.topLevel && duplicate.key == "articles" {
			return nil, &output.Error{Kind: "content_conflict", Message: "article update requires a single articles section; found duplicate articles sections"}
		}
	}
	root := index.document.Root.Content[0]
	for i := len(root.Content) - 2; i >= 0; i -= 2 {
		if root.Content[i].Value != "articles" {
			continue
		}
		section, err := model.CloneYAMLValue(root.Content[i+1])
		if err != nil {
			return nil, err
		}
		slot := position
		if section.Kind == yaml.MappingNode {
			// ReadIndex decodes the surviving mapping keys in their original order.
			seen := map[string]bool{}
			var slots []int
			for j := len(section.Content) - 2; j >= 0; j -= 2 {
				keyNode := section.Content[j]
				key := keyNode.Tag + "\x00" + keyNode.Value
				if !seen[key] {
					slots = append(slots, j+1)
					seen[key] = true
				}
			}
			if position >= len(slots) {
				break
			}
			slot = slots[len(slots)-1-position]
		}
		if slot >= len(section.Content) {
			break
		}
		record, err := model.CloneYAMLValue(section.Content[slot])
		if err != nil {
			return nil, err
		}
		if record.Kind != yaml.MappingNode {
			if section.Kind != yaml.MappingNode {
				break
			}
			key := section.Content[slot-1].Value
			record = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			setArticleScalar(record, "title", key)
		}
		if title != nil {
			setArticleScalar(record, "title", *title)
		}
		if status != nil {
			setArticleScalar(record, "status", *status)
		}
		setArticleScalar(record, "updated_at", timestamp)
		section.Content[slot] = record
		compactSequence := section.Kind == yaml.SequenceNode && section.Column <= root.Content[i].Column
		block, err := encodeIndexBlock(&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{root.Content[i], section}}, compactSequence)
		if err != nil {
			return nil, err
		}
		return replaceProtectedSection(index.document.Bytes(), "articles", block)
	}
	return nil, fmt.Errorf("indexed article record %d is missing", position)
}

func setArticleScalar(record *yaml.Node, key, value string) {
	for i := len(record.Content) - 2; i >= 0; i -= 2 {
		if record.Content[i].Value == key {
			node := record.Content[i+1]
			node.Kind, node.Tag, node.Value = yaml.ScalarNode, "!!str", value
			node.Content = nil
			return
		}
	}
	record.Content = append(record.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
}
