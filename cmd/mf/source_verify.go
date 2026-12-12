package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/alswl/mind-forge/internal/i18n"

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
	if flagPresent(command, "entry") && number == 0 {
		number = -1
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
			err = renderCollectionBatch(e.Stdout, batch, commandPrinter(command))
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

func renderCollectionBatch(w io.Writer, batch source.CollectionBatch, printer *i18n.Printer) error {
	rows := output.List{Plural: "entries"}
	for _, heading := range []string{"entry", "kind", "label", "status", "severity", "detail"} {
		rows.Headers = append(rows.Headers, printer.Text("collection.header."+heading))
	}
	for _, result := range batch.Results {
		var details []string
		if result.Reason == source.CollectionDescriptorChanged {
			if result.HTTPStatus != 0 {
				details = append(details, fmt.Sprintf("HTTP %d", result.HTTPStatus))
			}
			details = append(details, result.Reason, printer.Text("collection.descriptor_changed"), printer.Text("collection.descriptor_hint"))
		} else if result.Reason != "" {
			detail := result.Reason
			if printer.Chinese() {
				detail = printer.Text("collection.reason", result.Reason)
			}
			details = append(details, detail)
		}
		if result.Snapshot != nil {
			details = append(details, result.Snapshot.File)
		}
		if len(details) == 0 && result.HTTPStatus != 0 {
			details = append(details, fmt.Sprintf("HTTP %d", result.HTTPStatus))
		}
		rows.Rows = append(rows.Rows, output.TextCells(fmt.Sprint(result.Entry), result.Kind, result.Label, result.Status, result.Severity, strings.Join(details, " · ")))
	}
	return output.RenderRaw(w, "text", output.RenderList(rows, output.ListOptions{}))
}
