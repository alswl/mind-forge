package model

import (
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

type ArticleImages map[string]ArticleImageOwner

type ArticleImageOwner struct {
	Metadata ArticleImageMetadata `json:"metadata,omitempty" yaml:"metadata,omitempty"`
	Renders  []ArticleImageRule   `json:"renders" yaml:"renders"`
}

type ArticleImageMetadata struct {
	Copyright *string   `json:"copyright,omitempty" yaml:"copyright,omitempty"`
	Tags      *[]string `json:"tags,omitempty" yaml:"tags,omitempty"`
	Watermark *string   `json:"watermark,omitempty" yaml:"watermark,omitempty"`
}

type ArticleImageRule struct {
	ID       string               `json:"id" yaml:"id"`
	Select   []string             `json:"select" yaml:"select"`
	Sources  []string             `json:"sources" yaml:"sources"`
	Target   string               `json:"target" yaml:"target"`
	Failure  string               `json:"failure,omitempty" yaml:"failure,omitempty"`
	Renderer ArticleImageRenderer `json:"renderer" yaml:"renderer"`
}

type ArticleImageRenderer struct {
	Executable string   `json:"executable" yaml:"executable"`
	Args       []string `json:"args,omitempty" yaml:"args,omitempty"`
}

var articleImageID = regexp.MustCompile("^[a-z][a-z0-9_-]*$")

func imageConfigError(node *yaml.Node, field string) error {
	return fmt.Errorf("build.article_images %s is invalid at line %d", field, node.Line)
}

func imageObject(node *yaml.Node, field string, allowed ...string) (map[string]*yaml.Node, error) {
	if node.Kind != yaml.MappingNode || node.Tag != "!!map" {
		return nil, imageConfigError(node, field)
	}
	fields := make(map[string]*yaml.Node)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		if key.Tag == "!!str" && fields[key.Value] != nil && containsImageValue(allowed, key.Value) {
			return nil, imageConfigError(key, field+"."+key.Value+" (duplicate)")
		}
		if key.Tag != "!!str" || fields[key.Value] != nil || (len(allowed) > 0 && !containsImageValue(allowed, key.Value)) {
			return nil, imageConfigError(key, field+" key (unknown or duplicate)")
		}
		fields[key.Value] = node.Content[i+1]
	}
	return fields, nil
}

func containsImageValue(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func imageStrings(node *yaml.Node, field string, unique bool) ([]string, error) {
	if node.Kind != yaml.SequenceNode || node.Tag != "!!seq" {
		return nil, imageConfigError(node, field)
	}
	values := make([]string, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Tag != "!!str" || (unique && containsImageValue(values, item.Value)) || strings.ContainsRune(item.Value, 0) {
			return nil, imageConfigError(item, field)
		}
		values = append(values, item.Value)
	}
	return values, nil
}

func imageMetadataText(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	return trimmed, trimmed != "" && !strings.ContainsFunc(text, func(r rune) bool {
		return unicode.IsControl(r) || r == '\u2028' || r == '\u2029'
	})
}

func (metadata *ArticleImageMetadata) UnmarshalYAML(node *yaml.Node) error {
	fields, err := imageObject(node, "metadata", "copyright", "tags", "watermark")
	if err != nil {
		return err
	}
	for _, field := range []struct {
		name string
		dest **string
	}{{"copyright", &metadata.Copyright}, {"watermark", &metadata.Watermark}} {
		if item := fields[field.name]; item != nil {
			value, valid := imageMetadataText(item.Value)
			if item.Tag != "!!str" || !valid {
				return imageConfigError(item, "metadata."+field.name)
			}
			*field.dest = &value
		}
	}
	if item := fields["tags"]; item != nil {
		values, err := imageStrings(item, "metadata.tags", false)
		if err != nil {
			return err
		}
		tags := make([]string, 0, len(values))
		for _, raw := range values {
			value, valid := imageMetadataText(raw)
			if !valid || containsImageValue(tags, value) {
				return imageConfigError(item, "metadata.tags")
			}
			tags = append(tags, value)
		}
		metadata.Tags = &tags
	}
	return nil
}

func (rule *ArticleImageRule) UnmarshalYAML(node *yaml.Node) error {
	fields, err := imageObject(node, "render", "id", "select", "sources", "target", "failure", "renderer")
	if err != nil {
		return err
	}
	for _, name := range []string{"id", "select", "sources", "target", "renderer"} {
		if fields[name] == nil {
			return imageConfigError(node, "render."+name+" (required)")
		}
	}
	id, target := fields["id"], fields["target"]
	if id.Tag != "!!str" || !articleImageID.MatchString(id.Value) {
		return imageConfigError(id, "render.id")
	}
	if target.Tag != "!!str" || !ImageRelativePath(target.Value) || path.Ext(target.Value) != ".png" {
		return imageConfigError(target, "render.target")
	}
	rule.ID, rule.Target, rule.Failure = id.Value, target.Value, "required"
	if item := fields["failure"]; item != nil {
		if item.Tag != "!!str" || (item.Value != "required" && item.Value != "optional") {
			return imageConfigError(item, "render.failure")
		}
		rule.Failure = item.Value
	}
	rule.Select, err = imageStrings(fields["select"], "render.select", true)
	if err != nil || len(rule.Select) == 0 {
		return imageConfigError(fields["select"], "render.select")
	}
	for _, selector := range rule.Select {
		switch selector {
		case "banner.text", "banner.level", "copyright", "tags", "watermark":
		default:
			return imageConfigError(fields["select"], "render.select (unknown selector)")
		}
	}
	rule.Sources, err = imageStrings(fields["sources"], "render.sources", true)
	if err != nil {
		return err
	}
	for _, source := range rule.Sources {
		if !ImageRelativePath(source) {
			return imageConfigError(fields["sources"], "render.sources")
		}
	}
	renderer := fields["renderer"]
	properties, err := imageObject(renderer, "renderer", "executable", "args")
	if err != nil {
		return err
	}
	file := properties["executable"]
	if file == nil || file.Tag != "!!str" ||
		!((strings.HasPrefix(file.Value, "./") && ImageRelativePath(file.Value[2:])) ||
			(strings.HasPrefix(file.Value, "/") && ImageRelativePath(file.Value[1:]))) {
		return imageConfigError(renderer, "renderer.executable")
	}
	rule.Renderer.Executable = file.Value
	if args := properties["args"]; args != nil {
		rule.Renderer.Args, err = imageStrings(args, "renderer.args", false)
	}
	return err
}

func ImageRelativePath(value string) bool {
	return value != "" && value != "." && value != ".." && !strings.HasPrefix(value, "../") &&
		!path.IsAbs(value) && path.Clean(value) == value && !strings.ContainsRune(value, '\\') &&
		!strings.ContainsFunc(value, unicode.IsControl)
}

func (owners *ArticleImages) UnmarshalYAML(node *yaml.Node) error {
	fields, err := imageObject(node, "owner mapping")
	if err != nil {
		return err
	}
	result := make(ArticleImages, len(fields))
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		entry := fields[key.Value]
		properties, err := imageObject(entry, "owner", "metadata", "renders")
		if err != nil {
			return err
		}
		render := properties["renders"]
		if render == nil || render.Kind != yaml.SequenceNode || render.Tag != "!!seq" || len(render.Content) == 0 {
			return imageConfigError(entry, "owner.renders")
		}
		var owner ArticleImageOwner
		if metadata := properties["metadata"]; metadata != nil {
			if err := owner.Metadata.UnmarshalYAML(metadata); err != nil {
				return err
			}
		}
		ids := make(map[string]bool)
		for _, item := range render.Content {
			var rule ArticleImageRule
			if err := rule.UnmarshalYAML(item); err != nil {
				return err
			}
			if ids[rule.ID] {
				return imageConfigError(item, "render.id (duplicate)")
			}
			ids[rule.ID] = true
			owner.Renders = append(owner.Renders, rule)
		}
		result[key.Value] = owner
	}
	*owners = result
	return nil
}

// The legacy banner decoder accepts some YAML coercions. Controlled renderer
// inputs require scalar strings without changing legacy-only banner decoding.
func validateArticleImageBanner(build *yaml.Node) error {
	if build.Kind != yaml.MappingNode {
		return nil
	}
	var declarations, banner *yaml.Node
	for i := 0; i < len(build.Content); i += 2 {
		switch build.Content[i].Value {
		case "article_images":
			declarations = build.Content[i+1]
		case "banner":
			banner = build.Content[i+1]
		}
	}
	if declarations == nil {
		return nil
	}
	if declarations.Kind != yaml.MappingNode {
		return imageConfigError(declarations, "owner mapping")
	}
	var owners ArticleImages
	if err := owners.UnmarshalYAML(declarations); err != nil {
		return err
	}
	fields := make(map[string]*yaml.Node)
	for banner != nil && banner.Kind == yaml.AliasNode {
		banner = banner.Alias
	}
	if banner != nil && banner.Kind == yaml.MappingNode {
		var err error
		fields, err = mapping(banner)
		if err != nil {
			return imageConfigError(banner, "banner provenance")
		}
	}
	for _, owner := range owners {
		for _, rule := range owner.Renders {
			for _, selector := range rule.Select {
				key, selected := strings.CutPrefix(selector, "banner.")
				if !selected {
					continue
				}
				value := fields[key]
				if value != nil && value.Tag != "!!str" {
					return imageConfigError(value, selector)
				}
				if key == "level" && value != nil && !containsImageValue([]string{"note", "tip", "warning", "danger"}, value.Value) {
					return imageConfigError(value, selector)
				}
			}
		}
	}
	return nil
}
