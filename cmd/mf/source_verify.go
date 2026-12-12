package main

import (
	"fmt"
	"io"

	"github.com/alswl/mind-forge/internal/output"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/services/source"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("source verify", "source", newSourceVerifyCommand, func(e commandExecution) error {
		return executeCollectionBatch(e, false)
	})
}

func newSourceVerifyCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "verify"}, item, handler)
}

func executeCollectionBatch(e commandExecution, snapshot bool) error {
	command, application := e.Command, e.Application
	project, err := app.ResolveProject(application.RepoRoot, optionalFlag(command, "project"), application.CWD, false)
	if err != nil {
		return err
	}
	number, err := command.Flags().GetInt64("entry")
	if err != nil {
		return err
	}
	if flagPresent(command, "entry") && (number < 1 || number > 64) {
		return output.Usage("--entry must be a positive collection ordinal", "")
	}
	service := source.Service{}
	batch, err := service.RunCollection(command.Context(), project, e.Args[0], int(number), snapshot, boolFlag(command, "dry-run"))
	if err != nil {
		return err
	}
	if !application.Quiet {
		if application.Format == "json" {
			err = output.RenderSuccess(e.Stdout, "json", batch)
		} else {
			err = renderCollectionBatch(e.Stdout, batch)
		}
		if err != nil {
			return err
		}
	}
	if batch.Failed() {
		return &commandExit{1}
	}
	return nil
}

func renderCollectionBatch(w io.Writer, batch source.CollectionBatch) error {
	rows := output.List{Headers: []string{"ENTRY", "KIND", "LABEL", "STATUS", "SEVERITY", "DETAIL"}, Plural: "entries"}
	for _, result := range batch.Results {
		detail := result.Reason
		if result.Snapshot != nil {
			detail = result.Snapshot.File
		} else if detail == "" && result.HTTPStatus != 0 {
			detail = fmt.Sprintf("HTTP %d", result.HTTPStatus)
		}
		rows.Rows = append(rows.Rows, output.TextCells(fmt.Sprint(result.Entry), result.Kind, result.Label, result.Status, result.Severity, detail))
	}
	return output.RenderRaw(w, "text", output.RenderList(rows, output.ListOptions{}))
}
