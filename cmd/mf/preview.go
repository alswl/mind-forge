package main

import (
	"fmt"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	server "github.com/alswl/mind-forge/pkg/server/preview"
	"github.com/alswl/mind-forge/pkg/services/preview"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("preview", "", newPreviewCommand, runPreview)
}

func newPreviewCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "preview"}, item, handler)
}

func runPreview(e commandExecution) error {
	ctx := e.Command.Context()
	source, err := preview.Open(ctx, e.Application.CWD, e.Args[0])
	if err == nil {
		defer source.Close()
		err = server.Serve(ctx, stringFlag(e.Command, "listen"), source, func(url string) error {
			if e.Application.Format == "json" {
				return output.RenderSuccess(e.Stdout, "json", map[string]any{"url": url})
			}
			_, err := fmt.Fprintln(e.Stdout, url)
			return err
		})
	}
	if err != nil {
		return &outcome.Error{Kind: "preview_failed", Message: err.Error(), Cause: err}
	}
	return nil
}
