package content

import (
	"context"
	"errors"
	"fmt"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/common/outcome"
)

type OutputSourceMetadata struct {
	Path        string         `json:"path"`
	FrontMatter map[string]any `json:"front_matter"`
}

type OutputMetadataView struct {
	Identity string                 `json:"identity"`
	Sources  []OutputSourceMetadata `json:"sources"`
}

// ReadOutputMetadata validates and reads each source independently.
func ReadOutputMetadata(ctx context.Context, project string, item model.Output) (OutputMetadataView, error) {
	sources, err := ReadOutputSources(ctx, project, item)
	if err != nil {
		return OutputMetadataView{}, err
	}
	view := OutputMetadataView{Identity: item.Identity, Sources: make([]OutputSourceMetadata, 0, len(sources))}
	var invalid []error
	for _, source := range sources {
		if err := ctx.Err(); err != nil {
			return OutputMetadataView{}, err
		}
		fields, err := markdown.ParseFrontMatter(source.Content)
		if err != nil {
			invalid = append(invalid, fmt.Errorf("%s: %w", source.Path, err))
			continue
		}
		view.Sources = append(view.Sources, OutputSourceMetadata{Path: source.Path, FrontMatter: fields})
	}
	if err := errors.Join(invalid...); err != nil {
		return OutputMetadataView{}, outcome.Usage(err.Error(), "")
	}
	return view, nil
}
