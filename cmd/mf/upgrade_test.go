package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUpgradeAppearsInRootHelp(t *testing.T) {
	for _, layout := range []struct{ name, columns string }{
		{"default", ""},
		{"80-columns", "80"},
	} {
		t.Run(layout.name, func(t *testing.T) {
			t.Setenv("COLUMNS", layout.columns)
			var stdout, stderr bytes.Buffer
			require.Zero(t, Run(t.Context(), []string{"--help"}, &stdout, &stderr))
			require.Empty(t, stderr.String())
			_, commands, found := strings.Cut(stdout.String(), "\nCommands:\n")
			require.True(t, found)
			commands, _, found = strings.Cut(commands, "\n\nOptions:")
			require.True(t, found)
			require.Regexp(t, `(?m)^  upgrade[[:blank:]]+Upgrade an official installation to the latest stable release$`, commands)
		})
	}
}
