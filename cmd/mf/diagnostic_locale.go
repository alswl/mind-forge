package main

import (
	"io"

	"github.com/alswl/mind-forge/internal/output"
	"github.com/spf13/cobra"
)

func renderCommandError(command *cobra.Command, stderr io.Writer, format string, failure *output.Error) error {
	if command == nil || format == "json" || failure.Display == nil {
		return output.RenderError(stderr, format, failure)
	}
	printer := commandPrinter(command)
	switch command.CommandPath() {
	case "mf mind list", "mf mind show", "mf term list", "mf term remove", "mf source verify", "mf source snapshot", "mf serve":
		if printer.Chinese() {
			localized := *failure
			display := failure.Display
			if display.MessageKey != "" {
				localized.Message = printer.Text(display.MessageKey, display.Values...)
			}
			if display.HintKey != "" {
				hint := printer.Text(display.HintKey)
				localized.Hint = &hint
			}
			return output.RenderErrorText(stderr, &localized, printer.Text("business.error_prefix"), printer.Text("business.hint_prefix"), printer.Text("business.help", "mf"))
		}
	}
	return output.RenderError(stderr, format, failure)
}
