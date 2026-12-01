package main

import "github.com/spf13/cobra"

func init() {
	registerCommand("deck", "", newDeckCommand, func(e commandExecution) error { return e.Command.Help() })
}

func newDeckCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "deck"}, item, handler)
}
