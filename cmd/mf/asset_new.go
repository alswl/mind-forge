package main

import (
	"io"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/asset"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("asset new", "asset", newAssetNewCommand, func(e commandExecution) error {
		return executeAssetNew(e.Command, e.Application, e.Args, e.Stdout, e.Stderr)
	})
}

func newAssetNewCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	command := &cobra.Command{Use: "new"}
	return configureCommand(command, item, handler)
}

func executeAssetNew(command *cobra.Command, application *app.Context, args []string, stdout, stderr io.Writer) error {
	project, err := app.ResolveProject(application.RepoRoot, optionalFlag(command, "project"), application.CWD, true)
	if err != nil {
		return err
	}
	view := *application
	view.RepoRoot = project
	service := asset.Service{}
	dryRun := boolFlag(command, "dry-run")
	result := output.VerbResult{Kind: "asset", DryRun: dryRun, Details: map[string]any{}}
	patch := assetProvenance(command)
	if err := patch.Validate(); err != nil {
		return err
	}
	fields := patch.Apply(&model.Asset{})
	switch {
	default:

		result.Verb = output.Add
		if dryRun {
			preview := asset.PreviewNew(args[0], optionalFlag(command, "name"))
			name := preview.Name
			result.Identity, result.Path = name, &name
			result.Details["source"] = preview.Source
			if len(fields) > 0 {
				result.Details["changes"] = fields
			}
			break
		}
		tags, _ := command.Flags().GetStringArray("tag")
		item, err := service.Add(project, application.CWD, args[0], asset.AddOptions{Name: optionalFlag(command, "name"), Tags: tags, Link: boolFlag(command, "link"), Force: boolFlag(command, "force"), Provenance: patch})
		if err != nil {
			return err
		}
		result.Identity, result.Path = item.Path, &item.Path
		mode := "copy"
		if boolFlag(command, "link") {
			mode = "link"
		}
		result.Details = map[string]any{"name": item.Name, "type": item.Kind, "path": item.Path, "size": item.Size, "hash": item.Hash, "tags": item.Tags, "added_at": item.AddedAt, "mode": mode}
		if item.SourceURL != nil {
			result.Details["source_url"] = *item.SourceURL
		}
		if item.Description != nil {
			result.Details["description"] = *item.Description
		}
	}

	return renderAssetMutation(stdout, &view, result, fields)
}
