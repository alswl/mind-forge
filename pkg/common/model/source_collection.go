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
	extra, verificationExtra, snapshotExtra YAMLFields
	Kind                                    string                       `json:"kind" yaml:"kind"`
	Label                                   string                       `json:"label" yaml:"label"`
	URL                                     string                       `json:"url" yaml:"url"`
	Description                             string                       `json:"description" yaml:"description"`
	Verification                            SourceCollectionVerification `json:"verification" yaml:"verification"`
	Snapshot                                *SourceCollectionSnapshot    `json:"snapshot,omitempty" yaml:"snapshot,omitempty"`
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

func (entry *SourceCollectionEntry) UnmarshalYAML(node *yaml.Node) error {
	fields, err := mapping(node)
	if err != nil {
		return err
	}
	type wire SourceCollectionEntry
	var decoded wire
	if err := node.Decode(&decoded); err != nil {
		return err
	}
	*entry = SourceCollectionEntry(decoded)
	entry.extra = unknownFields(node, "kind", "label", "url", "description", "verification", "snapshot")
	if fields["verification"] != nil {
		entry.verificationExtra = unknownFields(fields["verification"], "status", "http_status", "reason")
	}
	if fields["snapshot"] != nil {
		entry.snapshotExtra = unknownFields(fields["snapshot"], "sha256", "size", "file")
	}
	return nil
}

func (entry SourceCollectionEntry) MarshalYAML() (any, error) {
	verification, err := flattenYAML(entry.Verification, entry.verificationExtra)
	if err != nil {
		return nil, err
	}
	var snapshot *yaml.Node
	if entry.Snapshot != nil {
		snapshot, err = flattenYAML(entry.Snapshot, entry.snapshotExtra)
		if err != nil {
			return nil, err
		}
	}
	return flattenYAML(struct {
		Kind         string     `yaml:"kind"`
		Label        string     `yaml:"label"`
		URL          string     `yaml:"url"`
		Description  string     `yaml:"description"`
		Verification *yaml.Node `yaml:"verification"`
		Snapshot     *yaml.Node `yaml:"snapshot,omitempty"`
	}{entry.Kind, entry.Label, entry.URL, entry.Description, verification, snapshot}, entry.extra)
}

func (entry SourceCollectionEntry) MarshalJSON() ([]byte, error) {
	fields := map[string]any{"kind": entry.Kind, "label": entry.Label, "url": entry.URL, "description": entry.Description}
	verification, err := jsonWithCollectionExtras(entry.Verification, entry.verificationExtra)
	if err != nil {
		return nil, err
	}
	fields["verification"] = verification
	if entry.Snapshot != nil {
		snapshot, err := jsonWithCollectionExtras(entry.Snapshot, entry.snapshotExtra)
		if err != nil {
			return nil, err
		}
		fields["snapshot"] = snapshot
	}
	return flattenJSON(fields, entry.extra)
}

func jsonWithCollectionExtras(value any, extra YAMLFields) (json.RawMessage, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var fields map[string]any
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return nil, err
	}
	return flattenJSON(fields, extra)
}
