package main

import (
	"io"

	"github.com/alswl/mind-forge/pkg/services/deck"
	"github.com/alswl/mind-forge/pkg/services/report"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("deck build", "deck", newDeckBuildCommand, runDeckBuild)
}

func newDeckBuildCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "build"}, item, handler)
}

func runDeckBuild(e commandExecution) error {
	request := deck.BuildRequest{
		Repo: e.Application.RepoRoot, CWD: e.Application.CWD, Selector: e.Args[0],
		Destination: stringFlag(e.Command, "out"), Project: optionalFlag(e.Command, "project"),
		Page: optionalFlag(e.Command, "page"),
	}
	artifact, err := deck.Build(e.Command.Context(), request, report.ProcessWorker{Stderr: io.Discard})
	if err != nil {
		return err
	}
	return renderTerm(e.Application, e.Stdout, e.Stderr, artifact, "Deck built: "+artifact.Output, artifact.Warnings)
}
