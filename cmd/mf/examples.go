package main

import (
	"fmt"
	"strings"

	"github.com/alswl/mind-forge/internal/i18n"
)

func ExamplesText(examples []HelpExample) string {
	return examplesText(examples, nil)
}

func examplesText(examples []HelpExample, printer *i18n.Printer) string {
	if len(examples) == 0 {
		return ""
	}
	var text strings.Builder
	fmt.Fprintln(&text, printer.Text("help.examples"))
	for _, example := range examples {
		fmt.Fprintf(&text, "  %s\n", printer.Text("help.prerequisites"))
		for _, step := range example.Prerequisites {
			fmt.Fprintf(&text, "    %s\n", step)
		}
		fmt.Fprintf(&text, "  %s\n    %s\n  %s %s\n", printer.Text("help.command"), strings.ReplaceAll(example.Command, "\n", "\n    "), printer.Text("help.effect"), example.Effect)
	}
	return text.String()
}
