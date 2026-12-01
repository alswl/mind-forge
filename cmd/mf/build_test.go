package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildFileDispatchMatchesCompatibilityCommand(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	require.NoError(t, os.WriteFile("notes.md", []byte("# Synthetic note\n"), 0644))
	for _, tc := range []struct {
		name, source string
		flags        []string
		code         int
	}{
		{"adjacent", "notes.md", nil, 0},
		{"explicit", "notes.md", []string{"--out", "preview/notes.html"}, 0},
		{"missing", "absent.md", nil, 1},
		{"overlap", "notes.md", []string{"--out", "notes.md"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oldOut, oldErr, oldCode := runBuildTest(t, append([]string{"build-file", tc.source}, tc.flags...)...)
			newOut, newErr, newCode := runBuildTest(t, append([]string{"build", "--file", tc.source}, tc.flags...)...)
			require.Equal(t, tc.code, oldCode, oldErr)
			require.Equal(t, oldCode, newCode, newErr)
			require.Equal(t, oldOut, newOut)
			require.Equal(t, oldErr, newErr)
		})
	}

	stdout, stderr, code := runBuildTest(t, "build", "--file", "notes.md", "--format", "html")
	require.Zero(t, code, stderr)
	require.Empty(t, stderr)
	for _, field := range []string{`"command":"mf"`, `"status":"ok"`, `"source":`, `"output":`, `"format":"html"`, `"size_bytes":`, `notes.html"`} {
		require.Contains(t, stdout, field)
	}
}

func TestBuildSelectorsAndModeFlags(t *testing.T) {
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("notes.md", []byte("# Synthetic note\n"), 0644))
	for _, tc := range []struct {
		flags []string
		want  string
	}{
		{nil, "--file"},
		{[]string{"--file"}, "a value is required"},
		{[]string{"--file="}, "paths must not be empty"},
		{[]string{"notes.md", "--file", "notes.md"}, "cannot be used"},
		{[]string{"--file", "notes.md", "-n"}, "--dry-run"},
		{[]string{"--file", "notes.md", "-p", "lab"}, "--project"},
		{[]string{"--file", "notes.md", "--root", "."}, "--root"},
		{[]string{"notes.md", "--watch"}, "--file"},
		{[]string{"--file", "notes.md", "--format", "markdown"}, "markdown"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			stdout, stderr, code := runBuildTest(t, append([]string{"build"}, tc.flags...)...)
			require.Equal(t, 2, code, stderr)
			require.Empty(t, stdout)
			require.Contains(t, stderr, `"kind":"usage"`)
			require.Contains(t, stderr, tc.want)
		})
	}

	stdout, stderr, code := runBuildTest(t, "build", "notes.md", "--format", "html")
	require.Equal(t, 1, code, stderr)
	require.Empty(t, stdout)
	require.Contains(t, stderr, `"kind":"not_in_mind_repo"`)
}

func runBuildTest(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	config := filepath.Join(t.TempDir(), "runtime.toml")
	require.NoError(t, os.WriteFile(config, nil, 0600))
	flags := []string{"--json", "--quiet=false", "--config", config}
	code := Run(t.Context(), append(flags, args...), &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}
