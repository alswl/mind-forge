package main

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	registerCommand("build", "", newBuildCommand, func(e commandExecution) error {
		if flagPresent(e.Command, "file") {
			return buildStandaloneFile(e, stringFlag(e.Command, "file"))
		}
		return buildCommand(e.Command, e.Application, e.Args, e.Stdout, e.Stderr, e.ProcessIO)
	})
}

func newBuildCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	command, err := configureCommand(&cobra.Command{Use: "build"}, item, handler)
	if err != nil {
		return nil, err
	}
	command.Args = validateBuild
	return command, nil
}

func validateBuild(command *cobra.Command, args []string) error {
	if err := validateCommand(command, args); err != nil {
		return err
	}
	if !flagPresent(command, "file") {
		if len(args) == 0 {
			return &parseFailure{kind: "build_selector", value: "provide an <ARTICLE> selector or --file <PATH>"}
		}
		return nil
	}
	if len(args) != 0 {
		return &parseFailure{kind: "conflict", label: "--file <PATH>", other: "<ARTICLE>"}
	}
	if flagPresent(command, "format") && stringFlag(command, "format") != "html" {
		return &parseFailure{kind: "build_format", value: "--file renders HTML and cannot be used with --format markdown"}
	}
	return nil
}

func buildDiagnosticSpec(command *cobra.Command, item CommandSpec, failure *parseFailure) CommandSpec {
	if flagPresent(command, "file") || flagPresent(command, "watch") ||
		failure.flag.Name == "file" || failure.flag.Name == "watch" || failure.kind == "build_selector" {
		return item
	}
	// Managed build errors retain the original usage and required selector.
	item.Usage, _, _ = strings.Cut(item.Usage, " | ")
	item.Arguments = slices.Clone(item.Arguments)
	item.Arguments[0].Required = true
	return item
}
