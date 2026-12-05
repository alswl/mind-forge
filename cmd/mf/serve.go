package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/internal/output"
	server "github.com/alswl/mind-forge/pkg/server/preview"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("serve", "", newServeCommand, runServe)
}

func newServeCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "serve"}, item, handler)
}

func runServe(e commandExecution) error {
	source := stringFlag(e.Command, "file")
	switch strings.ToLower(filepath.Ext(source)) {
	case ".md", ".markdown":
	default:
		return output.Usage("--file requires a Markdown file (.md or .markdown)", "")
	}
	file, err := build.NewFileBuild(e.Application.CWD, source, nil)
	if err != nil {
		return err
	}
	includePrivate := boolFlag(e.Command, "include-private")
	report := func(err error) error {
		var failure *output.Error
		if !errors.As(err, &failure) {
			failure = &output.Error{Kind: "serve_failed", Message: err.Error(), Cause: err}
		}
		return output.RenderError(e.Stderr, e.Application.Format, failure)
	}
	return server.ServeFile(e.Command.Context(), file, boolFlag(e.Command, "watch"), includePrivate, func(url string) error {
		if e.Application.Format == "json" {
			return output.RenderSuccess(e.Stdout, "json", map[string]any{"url": url, "include_private": includePrivate})
		}
		_, err := fmt.Fprintln(e.Stdout, url)
		return err
	}, report)
}
