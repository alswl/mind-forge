//go:build darwin || linux

package main

import (
	"github.com/alswl/mind-forge/internal/output"
	"github.com/alswl/mind-forge/pkg/services/upgrade"
	"github.com/spf13/cobra"
)

func init() {
	registerCommand("upgrade", "", newUpgradeCommand, func(e commandExecution) error {
		target := stringFlag(e.Command, "installed-mf")
		if target == "" && flagPresent(e.Command, "installed-mf") {
			return output.Usage("expected a path for --installed-mf", "Pass the absolute path to the installed mf.")
		}
		result, err := upgrade.Run(e.Command.Context(), target)
		if err != nil || e.Application.Quiet {
			return err
		}
		return output.RenderSuccess(e.Stdout, e.Application.Format, result)
	})
}

func newUpgradeCommand(item CommandSpec, handler Handler) (*cobra.Command, error) {
	return configureCommand(&cobra.Command{Use: "upgrade"}, item, handler)
}
