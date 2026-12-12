package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/internal/i18n"
	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/outcome"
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
	fileMode := flagPresent(e.Command, "file")
	if fileMode && len(e.Args) != 0 {
		return serveUsage("business.serve.source_conflict")
	}
	if !fileMode && len(e.Args) == 0 {
		return serveUsage("business.serve.source_required")
	}
	includePrivate := boolFlag(e.Command, "include-private")
	watch := boolFlag(e.Command, "watch")
	report := func(err error) error {
		var failure *output.Error
		if !errors.As(err, &failure) {
			failure = &output.Error{Kind: "serve_failed", Message: err.Error(), Cause: err}
		}
		return output.RenderError(e.Stderr, e.Application.Format, failure)
	}
	announce := func(url string) error {
		if e.Application.Format == "json" {
			return output.RenderSuccess(e.Stdout, "json", map[string]any{"url": url, "include_private": includePrivate})
		}
		_, err := fmt.Fprintln(e.Stdout, url)
		return err
	}
	if !fileMode {
		if includePrivate {
			return serveUsage("business.serve.private_requires_file")
		}
		root, err := e.Application.RequireRepo()
		if err != nil {
			return err
		}
		source, err := build.NewOutputPreviewSource(root, e.Application.CWD, e.Args[0], optionalFlag(e.Command, "project"), e.ProcessIO)
		if err != nil {
			return err
		}
		return server.ServeOutput(e.Command.Context(), source, watch, announce, report)
	}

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
	return server.ServeFile(e.Command.Context(), file, watch, includePrivate, announce, report)
}

func serveUsage(key string) error {
	var english *i18n.Printer
	failure := output.Usage(english.Text(key), "")
	failure.Display = &outcome.DiagnosticText{MessageKey: key}
	return failure
}
