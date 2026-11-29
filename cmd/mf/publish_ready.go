package main

import (
	"fmt"

	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/publish"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("publish ready", "publish", newPublishReadyCommand, executePublishReady)
}

func newPublishReadyCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "ready"}, item, handler)
}

func executePublishReady(e commandExecution) error {
	a := e.Application
	selector := e.Args[0]
	project, err := content.ProjectFor(a.RepoRoot, a.CWD, optionalFlag(e.Command, "project"), &selector)
	if err != nil {
		return err
	}
	opts := publishRunOptions(e.Command)
	opts.FromConfirmation = boolFlag(e.Command, "from-confirmation")
	record, err := publish.Ready(a.RepoRoot, project, selector, opts)
	if err != nil {
		return err
	}
	data, err := jsonObject(record)
	if err != nil {
		return err
	}
	text := fmt.Sprintf("Ready %s %s", record.Identity, record.Revision)
	if record.Target == "" {
		text += "\nMarkdown " + record.ArtifactDigest
	} else {
		text += fmt.Sprintf(" for %s\nPayload %s\nDestination %s", record.Target, record.PayloadDigest, record.Destination)
	}
	return renderTerm(a, e.Stdout, e.Stderr, data, text, nil)
}
