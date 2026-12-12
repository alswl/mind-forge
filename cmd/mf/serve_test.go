package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestServeSelectsManagedOutputOrStandaloneFile(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "provide an Output or --file"},
		{[]string{"--file", "document.txt"}, 2, "--file requires a Markdown file"},
		{[]string{"projects/lab::brief::summary", "--file", "document.md"}, 2, "cannot be used together"},
		{[]string{"projects/lab::brief::summary", "--include-private"}, 2, "--include-private requires --file"},
		{[]string{"projects/lab::brief::summary"}, 1, "not_in_mind_repo"},
	} {
		stdout, stderr, code := runBuildTest(t, append([]string{"serve"}, tc.args...)...)
		require.Equal(t, tc.code, code, stderr)
		require.Empty(t, stdout)
		require.Contains(t, stderr, tc.want)
	}

	write := func(path, body string) {
		t.Helper()
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0600))
	}
	write("minds.yaml", "projects: [{name: lab, path: projects/lab, created_at: '2030-01-01T00:00:00Z'}]\n")
	write("projects/lab/mind.yaml", "schema: '1'\ncontent_layout: category\n")
	write("projects/lab/outputs/brief/summary.md", "# Example\n\n![Missing](../../assets/brief/gone.svg)\n")
	stdout, stderr, code := runBuildTest(t, "serve", "projects/lab::brief::summary")
	require.Equal(t, 1, code, stderr)
	require.Empty(t, stdout)
	require.Contains(t, stderr, "Cannot read a referenced resource")
	require.Contains(t, stderr, "assets/brief/gone.svg")
	require.NotContains(t, stderr, root)
}

func TestServeUsageErrorsUseInvocationLanguage(t *testing.T) {
	t.Chdir(t.TempDir())
	config := filepath.Join(t.TempDir(), "runtime.toml")
	require.NoError(t, os.WriteFile(config, nil, 0600))
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing", nil, "请提供 Output 或 --file <PATH>"},
		{"conflict", []string{"lab::brief::summary", "--file", "notes.md"}, "不能同时使用"},
		{"private", []string{"lab::brief::summary", "--include-private"}, "--include-private 需要与 --file 一同使用"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			flags := []string{"--config", config, "--lang", "zh-CN", "--output", "text", "serve"}
			require.Equal(t, 2, Run(t.Context(), append(flags, tc.args...), &stdout, &stderr))
			require.Contains(t, stderr.String(), tc.want)
		})
	}
}
