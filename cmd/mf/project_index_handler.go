package main

import (
	"io"
	"strings"
	"time"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/spf13/cobra"
)

// The parser rejects an explicit --all with -p. An inherited default can
// still be overridden by --all. Never turn an empty CLI selector into a scan.
func projectScope(command *cobra.Command) (*string, error) {
	if boolFlag(command, "all") {
		return nil, nil
	}
	selector := optionalFlag(command, "project")
	selection, _ := selectionFromCommand(command)
	if selector == nil && selection.OriginalProjectPresent || selector != nil && strings.TrimSpace(*selector) == "" {
		return nil, outcome.Usage("--project cannot be empty", "select one project with -p or use --all")
	}
	return selector, nil
}

func projectIndexCommand(command *cobra.Command, application *app.Context, stdout, stderr io.Writer) error {
	selector, err := projectScope(command)
	if err != nil {
		return err
	}
	root := application.RepoRoot
	if root == "" {
		root = application.CWD
	}
	result, warnings, err := content.IndexProjectsRequest(root, application.CWD, selector, boolFlag(command, "dry-run"), time.Time{})
	if err != nil {
		return err
	}
	if err := articleWarnings(stderr, warnings); err != nil {
		return err
	}
	if application.Quiet {
		return nil
	}
	if application.Format == "json" {
		data := output.VerbEnvelope(result)
		if len(warnings) > 0 {
			data["warnings"] = warnings
		}
		return output.RenderSuccess(stdout, "json", data)
	}
	return renderProjectVerb(stdout, application, result)
}

func projectLintCommand(command *cobra.Command, application *app.Context, stdout io.Writer) error {
	dryRun := boolFlag(command, "dry-run")
	drift := boolFlag(command, "article-drift")
	var objects []map[string]any
	var summary content.ProjectLintSummary
	selector, err := projectScope(command)
	if err != nil {
		return err
	}
	if drift {
		for _, flag := range []string{"fix", "dry-run", "rule", "severity", "max-warnings", "include-suggested", "min-confidence"} {
			if flagPresent(command, flag) {
				return outcome.Usage("--article-drift cannot be combined with --"+flag, "")
			}
		}
		objects, summary, err = content.LintArticleDriftRequest(command.Context(), application.RepoRoot, application.CWD, selector)
	} else {
		rules, _ := command.Flags().GetStringArray("rule")
		objects, summary, err = content.LintProjectRequest(application.RepoRoot, application.CWD, selector, rules, boolFlag(command, "fix") && !dryRun, optionalFlag(command, "severity"))
	}
	if err != nil {
		return err
	}

	if !application.Quiet {
		if application.Format == "json" {
			err = output.RenderSuccess(stdout, "json", map[string]any{"kind": "project", "issues": objects, "summary": summary, "dry_run": dryRun})
		} else {
			err = renderProjectVerb(stdout, application, projectLintResult(objects, summary, dryRun))
		}
		if err != nil {
			return err
		}
	}
	maxWarnings, _ := command.Flags().GetInt64("max-warnings")
	if summary.Errors > 0 || flagPresent(command, "max-warnings") && int64(summary.Warnings) > maxWarnings {
		return &commandExit{1}
	}
	return nil
}

func projectLintResult(issues []map[string]any, summary content.ProjectLintSummary, dryRun bool) output.VerbResult {
	values := make([]any, len(issues))
	for i, issue := range issues {
		values[i] = issue
	}
	counts := map[string]any{"errors": summary.Errors, "warnings": summary.Warnings, "fixed": summary.Fixed, "unfixed": summary.Unfixed}
	return output.VerbResult{Verb: output.Lint, Kind: "project", DryRun: dryRun, Details: map[string]any{"issues": values, "summary": counts}}
}
