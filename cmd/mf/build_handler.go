package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/alswl/mind-forge/internal/output"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/spf13/cobra"
)

func buildCommand(c *cobra.Command, a *app.Context, args []string, stdout, stderr io.Writer, processIO build.ProcessIO) error {
	options := buildOptions(c, a, processIO, stderr)
	p, err := build.PrepareRequest(a.RepoRoot, a.CWD, args[0], optionalFlag(c, "project"), optionalFlag(c, "out"), options)
	if err != nil {
		return err
	}

	selector := p.Selector
	if options.DryRun {
		plan := p.Plan
		plan.ImageRenders = output.ImagePlansForOutput(plan.ImageRenders)
		data, err := jsonObject(plan)
		if err != nil {
			return err
		}
		data["location"] = p.Location
		lines := []string{"Build Plan: " + p.Plan.Article, "  Input sources:"}
		for i, file := range p.Plan.InputFiles {
			lines = append(lines, fmt.Sprintf("    %d. %s (%.1f KB)", i+1, file.Path, float64(file.Size)/1024))
		}
		order := []string{}
		for _, part := range p.Plan.MergeOrder {
			order = append(order, strconv.Quote(part))
		}
		lines = append(lines, "  Merge order: ["+strings.Join(order, ", ")+"]", "  Output path: "+p.Plan.OutputPath, fmt.Sprintf("  Estimated size: %.1f KB", float64(p.Plan.EstimatedSize)/1024))
		if p.Plan.Banner != nil {
			level := "raw"
			if p.Plan.Banner.Level != nil {
				level = *p.Plan.Banner.Level
			}
			lines = append(lines, "  Banner: enabled, level="+level)
		}
		for _, stage := range p.Plan.Pipeline {
			lines = append(lines, fmt.Sprintf("  Pipeline: %s %s -> %s [%s]", stage.Rule, stage.Input, stage.Output, stage.Action))
		}
		for _, render := range p.Plan.ImageRenders {
			lines = append(lines, output.ImagePlanLines(render)...)
		}
		return renderTerm(a, stdout, stderr, data, strings.Join(lines, "\n"), nil)
	}
	artifact, warnings, err := p.ExecuteArtifact(a.RepoRoot, nil)
	if err != nil {
		return err
	}
	data := map[string]any{"article": selector, "location": p.Location, "format": p.Plan.Format, "output": p.Plan.OutputPath, "size_bytes": artifact.Size}
	if p.Location != nil {
		data["revision"] = artifact.Revision
		data["artifact_sha256"] = artifact.Digest
	}
	text := fmt.Sprintf("Article built: %s\n  Output: %s\n  Size: %.1f KB", selector, p.Plan.OutputPath, float64(artifact.Size)/1024)
	if len(artifact.ImageRenders) > 0 {
		data["image_renders"] = output.ImageResultsForOutput(artifact.ImageRenders)
		for _, render := range artifact.ImageRenders {
			text += "\n" + strings.Join(output.ImageResultLines(render), "\n")
		}
	}
	return renderTerm(a, stdout, stderr, data, text, warnings)
}

func buildOptions(command *cobra.Command, application *app.Context, streams build.ProcessIO, stderr io.Writer) build.Options {
	return build.Options{ProcessIO: streams.Diagnostics(stderr, application.Quiet), Context: command.Context(), Format: stringFlag(command, "format"), DryRun: boolFlag(command, "dry-run")}
}
