package deck_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/services/deck"
)

func TestDeckBuildPreservesPreflightErrors(t *testing.T) {
	for _, test := range []struct {
		name, config, kind, source string
		code                       int
		blockOutput                bool
	}{
		{"configuration parse", "schema: [", "parse_error", "mind.yaml", 1, false},
		{"layout overlap", "schema: '1'\nlayout: {assets: build}\n", "usage", "input root", 2, false},
		{"output I/O", "schema: '1'\ncontent_layout: category\n", "deck_publish_failed", "build/decks", 1, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			project, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			writeDeckFile(t, project, "mind.yaml", []byte(test.config))
			if test.blockOutput {
				writeDeckFile(t, project, "build", []byte("unrelated file"))
			}
			_, err = deck.Build(t.Context(), deck.BuildRequest{
				Repo: project, CWD: project, Selector: "annual::slides", Destination: "build/decks/trend.html",
			}, nil)
			var failure *output.Error
			require.ErrorAs(t, err, &failure)
			require.Equal(t, test.kind, failure.Kind)
			require.Equal(t, test.code, failure.ExitCode())
			require.Contains(t, failure.Message, test.source)
			switch test.kind {
			case "parse_error":
				require.NotNil(t, failure.Cause)
			case "deck_publish_failed":
				require.ErrorIs(t, err, syscall.ENOTDIR)
				var pathErr *os.PathError
				require.ErrorAs(t, err, &pathErr)
				original, readErr := os.ReadFile(filepath.Join(project, "build"))
				require.NoError(t, readErr)
				require.Equal(t, "unrelated file", string(original))
			}
		})
	}
}

func TestDeckBuildPreservesConfigurationPermissionError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read a configuration without read permission")
	}
	project, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	writeDeckFile(t, project, "mind.yaml", []byte("schema: '1'\n"))
	path := filepath.Join(project, "mind.yaml")
	require.NoError(t, os.Chmod(path, 0))
	_, err = deck.Build(t.Context(), deck.BuildRequest{
		Repo: project, CWD: project, Selector: "annual::slides", Destination: "build/decks/trend.html",
	}, nil)
	require.ErrorIs(t, err, os.ErrPermission)
	var original *os.PathError
	require.ErrorAs(t, err, &original)
	require.Equal(t, "mind.yaml", filepath.Base(original.Path))
	var failure *output.Error
	require.NotErrorAs(t, err, &failure)
}
