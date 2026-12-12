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
	registerCommand("asset check", "asset", newAssetCheckCommand, func(e commandExecution) error {
		return executeAssetCheck(e.Command, e.Application, e.Stdout)
	})
}

func newAssetCheckCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "check"}, item, handler)
}

func executeAssetCheck(command *cobra.Command, application *app.Context, stdout io.Writer) error {
	ctx := command.Context()
	if err := ctx.Err(); err != nil {
		return err
	}
	project, err := app.ResolveProject(application.RepoRoot, optionalFlag(command, "project"), application.CWD, false)
	if err != nil {
		return err
	}
	report, err := asset.Check(ctx, project)
	if err != nil || application.Quiet {
		return err
	}
	if application.Format == "json" {
		data, err := jsonObject(report)
		if err != nil {
			return err
		}
		data["kind"] = "asset"
		return output.RenderSuccess(stdout, "json", data)
	}
	var display strings.Builder
	for _, finding := range report.MissingReferences {
		fmt.Fprintf(&display, "%s:%d:%d: missing asset reference %q\n", finding.Article, finding.Line, finding.Column, finding.Target)
	}
	for _, finding := range report.HashMismatches {
		fmt.Fprintf(&display, "%q: hash changed (%s → %s)\n", finding.Path, finding.RecordedHash, finding.CurrentHash)
	}
	for _, group := range []struct {
		paths []string
		name  string
	}{
		{report.UnusedAssets, "registered asset has no resolved references"},
		{report.MissingFiles, "registered file missing"},
		{report.UnregisteredFiles, "unregistered file"},
	} {
		for _, name := range group.paths {
			fmt.Fprintf(&display, "%q: %s\n", name, group.name)
		}
	}
	if display.Len() == 0 {
		display.WriteString("No asset integrity issues found.\n")
	}
	return output.RenderRaw(stdout, "text", strings.TrimSuffix(display.String(), "\n"))
}
