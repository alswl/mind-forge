package main

import "github.com/spf13/cobra"

func init() {
	registerCommand("source snapshot", "source", newSourceSnapshotCommand, func(e commandExecution) error {
		return executeCollectionBatch(e, true)
	})
}

func newSourceSnapshotCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "snapshot"}, item, handler)
}
