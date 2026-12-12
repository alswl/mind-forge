package main

import (
	"fmt"
	"io"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
)

func renderArticleRelocation(stdout io.Writer, application *app.Context, result output.VerbResult) error {
	if err := renderProjectVerb(stdout, application, result); err != nil {
		return err
	}
	if application.Quiet || application.Format == "json" || !result.DryRun {
		return nil
	}
	files, planned := result.Details["changed_files"].([]string)
	if !planned {
		return nil
	}
	for _, file := range files {
		if _, err := fmt.Fprintf(stdout, "  %q\n", file); err != nil {
			return err
		}
	}
	links, _ := result.Details["reference_changes"].([]outcome.ReferenceChange)
	for _, link := range links {
		if _, err := fmt.Fprintf(stdout, "  %q  %q → %q\n", link.File, link.Old, link.New); err != nil {
			return err
		}
	}
	return nil
}
