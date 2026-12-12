package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/asset"
	"github.com/spf13/cobra"
)

func assetProvenance(command *cobra.Command) asset.Provenance {
	return asset.Provenance{SourceURL: optionalFlag(command, "source-url"), Description: optionalFlag(command, "description")}
}

func renderAssetMutation(stdout io.Writer, application *app.Context, result output.VerbResult, fields map[string]model.AssetFieldChange) error {
	if len(fields) == 0 || application.Quiet || application.Format == "json" {
		return renderProjectVerb(stdout, application, result)
	}
	profile := commandProfile(stdout, application)
	lines := []string{output.RenderVerb(result, output.DisplayOptions{RepoRoot: application.RepoRoot, Hyperlinks: profile.Hyperlinks})}
	for _, key := range []string{"source_url", "description"} {
		change, ok := fields[key]
		if !ok {
			continue
		}
		value := "(cleared)"
		if change.To != nil {
			value = fmt.Sprintf("%q", *change.To)
		}
		lines = append(lines, key+": "+value)
	}
	return output.RenderRaw(stdout, "text", strings.Join(lines, "\n"))
}

func renderAssetUpdates(stdout io.Writer, application *app.Context, items model.JSONArray[model.AssetUpdateResult], dryRun bool) error {
	if application.Quiet {
		return nil
	}
	changed, missing := 0, 0
	lines := []string{}
	if dryRun {
		lines = append(lines, "[dry-run] would update assets:")
	}
	for _, item := range items {
		if item.Changed {
			changed++
		}
		if item.Error != nil {
			missing++
		}
		switch {
		case item.Error != nil:
			lines = append(lines, "✗ missing  "+item.Path)
		case item.Changed:
			lines = append(lines, "✓ updated "+item.Path)
		default:
			lines = append(lines, "= unchanged "+item.Path)
		}
	}
	if application.Format == "json" {
		return output.RenderSuccess(stdout, "json", map[string]any{"kind": "asset", "dry_run": dryRun, "items": items, "summary": map[string]any{"total": len(items), "changed": changed, "missing": missing}})
	}
	lines = append(lines, fmt.Sprintf("%d assets, %d changed, %d missing", len(items), changed, missing))
	return output.RenderRaw(stdout, "text", strings.Join(lines, "\n"))
}
