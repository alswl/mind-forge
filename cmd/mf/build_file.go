package main

import (
	"errors"
	"fmt"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("build-file", "", newBuildFileCommand, buildFileCommand)
}

func newBuildFileCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "build-file"}, item, handler)
}

func buildFileCommand(e commandExecution) error {
	return buildStandaloneFile(e, e.Args[0])
}

func buildStandaloneFile(e commandExecution, source string) error {
	file, err := build.NewFileBuild(e.Application.CWD, source, optionalFlag(e.Command, "out"))
	if err != nil {
		return err
	}
	render := func(artifact build.FileArtifact) error {
		data := map[string]any{"source": file.Source, "output": file.Output, "format": "html", "size_bytes": artifact.Size}
		var warnings []string
		if artifact.Warning != "" {
			warnings = append(warnings, artifact.Warning)
		}
		return renderTerm(e.Application, e.Stdout, e.Stderr, data, fmt.Sprintf("HTML built: %s", file.Output), warnings)
	}
	ctx := e.Command.Context()
	if boolFlag(e.Command, "watch") {
		return file.Watch(ctx, func(artifact build.FileArtifact, err error) error {
			if err == nil {
				return render(artifact)
			}
			var failure *output.Error
			if !errors.As(err, &failure) {
				failure = output.Internal(err)
			}
			return output.RenderError(e.Stderr, e.Application.Format, failure)
		})
	}
	artifact, err := file.Execute(ctx)
	if err != nil {
		return err
	}
	return render(artifact)
}
