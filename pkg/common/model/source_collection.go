package model

import (
	"encoding/json"

	"go.yaml.in/yaml/v3"
)

type SourceCollection struct {
	opaque           *yaml.Node
	extra            YAMLFields
	Version          int                     `json:"version" yaml:"version"`
	DescriptorSHA256 string                  `json:"descriptor_sha256" yaml:"descriptor_sha256"`
	Entries          []SourceCollectionEntry `json:"entries" yaml:"entries"`
}

type SourceCollectionEntry struct {
	Kind         string                       `json:"kind" yaml:"kind"`
	Label        string                       `json:"label" yaml:"label"`
	URL          string                       `json:"url" yaml:"url"`
	Description  string                       `json:"description" yaml:"description"`
	Verification SourceCollectionVerification `json:"verification" yaml:"verification"`
	Snapshot     *SourceCollectionSnapshot    `json:"snapshot,omitempty" yaml:"snapshot,omitempty"`
}

type SourceCollectionVerification struct {
	Status     string `json:"status" yaml:"status"`
	HTTPStatus int    `json:"http_status,omitempty" yaml:"http_status,omitempty"`
	Reason     string `json:"reason,omitempty" yaml:"reason,omitempty"`
}

type SourceCollectionSnapshot struct {
	SHA256 string `json:"sha256" yaml:"sha256"`
	Size   int64  `json:"size" yaml:"size"`
	File   string `json:"file" yaml:"file"`
}

// Unsupported or malformed collections retain their original payload so
// unrelated index operations cannot rewrite or discard their fields.
func (collection *SourceCollection) UnmarshalYAML(node *yaml.Node) error {
	type wire SourceCollection
	var value wire
	if err := node.Decode(&value); err != nil || value.Version != 1 || len(value.Entries) == 0 || len(value.Entries) > 64 {
		*collection = SourceCollection{Version: value.Version, opaque: node}
		return nil
	}
	*collection = SourceCollection(value)
	collection.extra = unknownFields(node, "version", "descriptor_sha256", "entries")
	return nil
}

func (collection SourceCollection) MarshalYAML() (any, error) {
	if collection.opaque != nil {
		return collection.opaque, nil
	}
	type wire SourceCollection
	return flattenYAML(wire(collection), collection.extra)
}

func (collection SourceCollection) MarshalJSON() ([]byte, error) {
	if collection.opaque != nil {
		var value any
		if err := collection.opaque.Decode(&value); err != nil {
			return nil, err
		}
		return json.Marshal(value)
	}
	return flattenJSON(map[string]any{
		"version": collection.Version, "descriptor_sha256": collection.DescriptorSHA256, "entries": collection.Entries,
	}, collection.extra)
}
