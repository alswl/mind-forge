package main

import (
	"strings"

	"github.com/alswl/mind-forge/internal/i18n"
)

func localizedHelp(item CommandSpec, source string, printer *i18n.Printer) string {
	path := strings.Join(item.Path, " ")
	if !localizedHelpPath(path) {
		printer = nil
	}
	lines := strings.Split(strings.TrimRight(source, "\n"), "\n")
	option := "      --lang <LANG>             " + printer.Text("help.lang")
	added := false
	children := false
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "Usage: "):
			lines[i] = printer.Text("help.usage") + strings.TrimPrefix(line, "Usage:")
			children = false
		case line == "Commands:":
			lines[i] = printer.Text("help.commands")
			children = true
		case line == "Arguments:":
			lines[i] = printer.Text("help.arguments")
			children = false
		case line == "Options:":
			lines[i] = printer.Text("help.options")
			children = false
		case strings.HasPrefix(strings.TrimSpace(line), "-h, --help"):
			lines[i] = option + "\n" + line
			added = true
		case printer.Chinese() && i == 0 && !strings.HasPrefix(line, "Usage:"):
			if key := helpAboutKey(path); key != "" {
				lines[i] = printer.Text(key)
			}
		case printer.Chinese() && children && strings.HasPrefix(line, "  "):
			lines[i] = localizedChildAbout(line, path, printer)
		}
	}
	if !added {
		lines = append(lines, "", printer.Text("help.options"), option)
	}
	return strings.Join(lines, "\n") + "\n\n" + examplesText(item.Examples, printer)
}

func localizedHelpPath(path string) bool {
	switch path {
	case "", "mind", "mind list", "mind show", "term", "term list", "term remove", "source verify", "source snapshot":
		return true
	default:
		return false
	}
}

func helpAboutKey(path string) string {
	switch path {
	case "":
		return "help.root.about"
	case "mind", "term", "term list", "term remove", "report", "source verify", "source snapshot":
		return "help." + strings.ReplaceAll(path, " ", ".") + ".about"
	}
	return ""
}

func localizedChildAbout(line, parent string, printer *i18n.Printer) string {
	row := strings.TrimLeft(line, " ")
	name, rest, ok := strings.Cut(row, " ")
	if !ok {
		return line
	}
	key := helpAboutKey(strings.TrimSpace(parent + " " + name))
	if key == "" || strings.TrimSpace(rest) == "" {
		return line
	}
	description := strings.TrimLeft(rest, " ")
	_, metadata, found := strings.Cut(description, " [")
	prefix := line[:len(line)-len(description)]
	if found {
		return prefix + printer.Text(key) + " [" + metadata
	}
	return prefix + printer.Text(key)
}
