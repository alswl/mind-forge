package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("term correction add", "term correction", newTermCorrectionAddCommand, func(e commandExecution) error {
		return executeTermCorrectionAdd(e.Command, e.Application, e.Args, e.Stdout, e.Stderr)
	})
}

func newTermCorrectionAddCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	command := &cobra.Command{Use: "add"}
	return configureCommand(command, item, handler)
}

func executeTermCorrectionAdd(c *cobra.Command, a *app.Context, args []string, stdout, stderr io.Writer) error {

	return executeTermCorrectionAddDetails(c, a, args, stdout, stderr)
}

func executeTermCorrectionAddDetails(c *cobra.Command, a *app.Context, args []string, stdout, stderr io.Writer) error {
	scope, err := termScope(c, a)
	if err != nil {
		return err
	}
	name := args[0]
	dry := boolFlag(c, "dry-run")

	match, err := correctionOption(c, "match", "word", "substring", "pinyin")
	if err != nil {
		return err
	}
	fix, err := correctionOption(c, "fix", "required", "suggested")
	if err != nil {
		return err
	}
	boundary, err := correctionOption(c, "boundary", "loose", "standalone")
	if err != nil {
		return err
	}
	var pinyin **string
	if v := optionalFlag(c, "pinyin"); v != nil {
		if *v == "" {
			v = nil
		}
		pinyin = &v
	}

	corr := model.Correction{Original: args[1], Correct: args[2]}
	if match != nil {
		corr.Match = *match
	}
	if fix != nil {
		corr.Fix = *fix
	}
	if boundary != nil {
		corr.Boundary = *boundary
	}
	if pinyin != nil {
		corr.Pinyin = *pinyin
	}
	corr, created, warning, err := scope.AddCorrection(name, corr, dry)
	if err != nil {
		return correctionAddError(c, a.RepoRoot, args, err)
	}
	warnings := []string{}
	if warning != "" {
		warnings = append(warnings, warning)
	}
	data := map[string]any{"term": name, "scope": scope.Kind, "created": created, "correction": corr}
	if dry {
		result := output.VerbResult{Verb: output.Add, Kind: "term_correction", Identity: name + "::" + corr.Original, DryRun: true, Details: data}
		profile := commandProfile(stdout, a)
		return renderCorrection(a, stdout, stderr, output.VerbEnvelope(result), output.RenderVerb(result, output.DisplayOptions{RepoRoot: a.RepoRoot, Hyperlinks: profile.Hyperlinks}), warnings)
	}
	text := fmt.Sprintf("added correction \"%s\" → \"%s\" to term \"%s\"", corr.Original, corr.Correct, name)
	if !created {
		text = fmt.Sprintf("correction \"%s\" → \"%s\" already exists on term \"%s\", skipped", corr.Original, corr.Correct, name)
	}
	return renderCorrection(a, stdout, stderr, data, text, warnings)
}

func correctionAddError(c *cobra.Command, root string, args []string, err error) error {
	var failure *output.Error
	if !termMissing(err) || !errors.As(err, &failure) {
		return err
	}
	quote := func(value string) string {
		return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
	}
	location := " --root=" + quote(root)
	if settings, ok := runtimeFromCommand(c); ok && settings.Present["config"] {
		location += " --config=" + quote(settings.Config)
	}
	location += " --project=" + quote(stringFlag(c, "project"))

	create := "mf term new" + location + " -- " + quote(args[0])
	retry := "mf term correction add" + location
	for _, flag := range []string{"match", "fix", "boundary", "pinyin"} {
		if value := optionalFlag(c, flag); value != nil {
			retry += " --" + flag + "=" + quote(*value)
		}
	}
	if boolFlag(c, "dry-run") {
		retry += " --dry-run"
	}
	retry += " -- " + quote(args[0]) + " " + quote(args[1]) + " " + quote(args[2])
	hint := "Create the term (writes to the selected scope), then retry the correction.\n" + create + "\n" + retry
	result := *failure
	result.Hint = &hint
	return &result
}
