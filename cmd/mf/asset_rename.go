package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/alswl/mind-forge/internal/output"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/asset"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("asset rename", "asset", newAssetRenameCommand, func(e commandExecution) error {
		return executeAssetRename(e.Command, e.Application, e.Args, e.Stdout, e.Stderr)
	})
}

func newAssetRenameCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	command := &cobra.Command{Use: "rename"}
	return configureCommand(command, item, handler)
}

func executeAssetRename(command *cobra.Command, application *app.Context, args []string, stdout, stderr io.Writer) error {
	ctx := command.Context()
	if err := ctx.Err(); err != nil {
		return err
	}
	project, err := app.ResolveProject(application.RepoRoot, optionalFlag(command, "project"), application.CWD, false)
	if err != nil {
		return err
	}
	view := *application
	view.RepoRoot = project
	dryRun := boolFlag(command, "dry-run")
	plan, err := asset.PlanRename(ctx, application.RepoRoot, project, args[0], args[1], boolFlag(command, "force"))
	if err != nil {
		return err
	}
	result := output.VerbResult{
		Kind: "asset", DryRun: dryRun, Verb: output.Rename, Identity: args[1], OldIdentity: &args[0],
		Details: map[string]any{"replacements": plan.Replacements, "manual_review": plan.ManualReview},
	}
	if !dryRun {
		if err := (asset.Service{}).ApplyRenameWithHeldLock(ctx, plan); err != nil {
			return err
		}
		result.Path = &plan.NewPath
	}
	if err := renderProjectVerb(stdout, &view, result); err != nil || application.Quiet || application.Format == "json" {
		return err
	}
	var display strings.Builder
	for _, edit := range plan.Replacements {
		fmt.Fprintf(&display, "%s:%d:%d: %q → %q\n", edit.Article, edit.Line, edit.Column, edit.Old, edit.New)
	}
	for _, finding := range plan.ManualReview {
		fmt.Fprintf(&display, "%s:%d:%d: manual review: %s\n", finding.Article, finding.Line, finding.Column, finding.Reason)
	}
	if display.Len() == 0 {
		return nil
	}
	return output.RenderRaw(stdout, "text", strings.TrimSuffix(display.String(), "\n"))
}
