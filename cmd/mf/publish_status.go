package main

import (
	"fmt"
	"strings"

	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/publish"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("publish status", "publish", newPublishStatusCommand, executePublishStatus)
}

func newPublishStatusCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "status"}, item, handler)
}

func executePublishStatus(e commandExecution) error {
	a := e.Application
	selector := e.Args[0]
	project, err := content.ProjectFor(a.RepoRoot, a.CWD, optionalFlag(e.Command, "project"), &selector)
	if err != nil {
		return err
	}
	view, err := publish.Status(e.Command.Context(), a.RepoRoot, project, selector, optionalFlag(e.Command, "target"), optionalFlag(e.Command, "revision"))
	if err != nil {
		return err
	}
	data, err := jsonObject(view)
	if err != nil {
		return err
	}
	lines := []string{fmt.Sprintf("%s %s %s", view.State, view.Identity, view.Revision)}
	if view.Confirmation != nil {
		lines = append(lines, "  Confirmed Markdown "+view.Confirmation.ArtifactDigest)
	}
	if view.ConfirmationMatchesArtifact != nil {
		lines = append(lines, fmt.Sprintf("  Current Markdown %s matches confirmation=%t", view.CurrentArtifactDigest, *view.ConfirmationMatchesArtifact))
	}
	for _, record := range view.Records {
		lines = append(lines, fmt.Sprintf("  %s %s %s verified=%t", record.Target, record.Destination, record.PayloadDigest, record.DestinationVerified))
	}
	return renderTerm(a, e.Stdout, e.Stderr, data, strings.Join(lines, "\n"), nil)
}
