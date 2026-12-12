package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCorrectionAddMissingTermRecovery(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: []\n"), 0600))
	project := "lab's fixtures"
	projectDir := filepath.Join(root, "projects", project)
	require.NoError(t, os.MkdirAll(projectDir, 0700))
	require.NoError(t, os.WriteFile(filepath.Join(projectDir, "mind.yaml"), []byte("name: synthetic\n"), 0600))

	config := filepath.Join(root, "runtime.toml")
	require.NoError(t, os.WriteFile(config, []byte("project = \"lab's fixtures\"\n"), 0600))
	flags := []string{"term", "correction", "add", "--root=" + root, "--config=" + config}
	location := " --root='" + root + "' --config='" + config + "'"
	for _, tc := range []struct {
		name, projectArg, projectFlag, format, termPath string
	}{
		{"global override", "--project=", " --project=''", "text", filepath.Join(root, "minds-terms.yaml")},
		{"configured project", "", " --project='lab'\\''s fixtures'", "json", filepath.Join(projectDir, "mind-index.yaml")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{}, flags...)
			if tc.projectArg != "" {
				args = append(args, tc.projectArg)
			}
			args = append(args, "--output="+tc.format, "--fix=suggested", "--", "-Fixture's name", "mis:heard; \"raw\"", "better: text, `literal`")
			var stdout, stderr bytes.Buffer
			require.Equal(t, 1, Run(t.Context(), args, &stdout, &stderr))
			require.Empty(t, stdout.String())
			require.NoFileExists(t, tc.termPath)

			create := "mf term new" + location + tc.projectFlag + " -- '-Fixture'\\''s name'"
			retry := "mf term correction add" + location + tc.projectFlag + " --fix='suggested' -- '-Fixture'\\''s name' 'mis:heard; \"raw\"' 'better: text, `literal`'"
			if tc.format == "text" {
				require.Contains(t, stderr.String(), "error: term '-Fixture's name' not found")
				require.Contains(t, stderr.String(), "\n"+create+"\n")
				require.Contains(t, stderr.String(), "\n"+retry+"\n")
				return
			}
			var envelope struct {
				Status, Command string
				Error           struct{ Kind, Message, Hint string }
			}
			require.NoError(t, json.Unmarshal(stderr.Bytes(), &envelope))
			require.Equal(t, "error", envelope.Status)
			require.Equal(t, "mf", envelope.Command)
			require.Equal(t, "not_found", envelope.Error.Kind)
			require.Equal(t, "term '-Fixture's name' not found", envelope.Error.Message)
			require.Contains(t, envelope.Error.Hint, "\n"+create+"\n")
			require.Contains(t, envelope.Error.Hint, "\n"+retry)
		})
	}
}
