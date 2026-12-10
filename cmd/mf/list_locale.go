package main

import (
	"github.com/alswl/mind-forge/internal/i18n"
	"github.com/alswl/mind-forge/internal/output"
)

func localizeList(view *output.List, options output.ListOptions, tty bool, printer *i18n.Printer, headers ...string) {
	if !tty || !printer.Chinese() {
		return
	}
	view.Empty = printer.Text("list." + view.Plural + ".empty")
	if options.NoHeaders {
		return
	}
	for i, key := range headers {
		view.Headers[i] = printer.Text(key)
	}
}
