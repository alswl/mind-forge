package main

import (
	"io"

	"github.com/alswl/mind-forge/internal/output"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("output validate", "output", newOutputValidateCommand, func(e commandExecution) error {
		return executeOutputValidate(e.Command, e.Application, e.Args, e.Stdout)
	})
}

func newOutputValidateCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "validate"}, item, handler)
}

func executeOutputValidate(command *cobra.Command, application *app.Context, args []string, stdout io.Writer) error {
	project, err := content.ProjectFor(application.RepoRoot, application.CWD, optionalFlag(command, "project"), &args[0])
	if err != nil {
		return err
	}
	item, err := content.ResolveOutput(application.RepoRoot, project, args[0])
	if err != nil {
		return err
	}
	view, err := content.ReadOutputMetadata(command.Context(), project, item)
	if err != nil || application.Quiet {
		return err
	}
	paths := make([]string, 0, len(view.Sources))
	for _, source := range view.Sources {
		paths = append(paths, source.Path)
	}
	data := map[string]any{"identity": view.Identity, "valid": true, "sources": paths}
	if application.Format == "json" {
		return output.RenderSuccess(stdout, "json", data)
	}
	return renderMindText(data, application, stdout)
}
