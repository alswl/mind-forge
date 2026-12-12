package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestAssetIntegrityCommandDispatch(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"minds.yaml":                   "schema: '1'\nprojects: [./projects/lab]\n",
		"projects/lab/mind.yaml":       "schema: '1'\n",
		"projects/lab/mind-index.yaml": "schema: '1'\nassets:\n  logo: {name: logo, path: assets/logo.png}\n",
		"projects/lab/assets/logo.png": "asset bytes",
		"projects/lab/docs/article.md": "![Public](../assets/logo.png)\n> [!mf-private]\n> ![Private](../assets/logo.png)\n> synthetic private prose with logo.png\n![Missing](../assets/missing.png)\n",
	}
	for name, data := range files {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0755))
		require.NoError(t, os.WriteFile(file, []byte(data), 0644))
	}
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args = append([]string{"--root", root, "-p", "lab", "asset"}, args...)
		require.Zero(t, Run(t.Context(), args, &stdout, &stderr), stderr.String())
		return stdout.String()
	}
	report := run("check", "--json")
	require.Contains(t, report, "assets/missing.png")
	require.Contains(t, run("check"), "docs/article.md:5:12: missing asset reference")
	preview := run("rename", "logo", "assets/renamed.png", "--dry-run", "--json")
	require.NotContains(t, preview, "synthetic private prose")
	require.NoDirExists(t, filepath.Join(root, ".mind-forge"))
	article := filepath.Join(root, "projects/lab/docs/article.md")
	raw, err := os.ReadFile(article)
	require.NoError(t, err)
	require.Equal(t, files["projects/lab/docs/article.md"], string(raw))
	applied := run("rename", "logo", "assets/renamed.png", "--json")
	details := func(response string) json.RawMessage {
		t.Helper()
		var envelope struct {
			Data struct {
				Details json.RawMessage `json:"details"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal([]byte(response), &envelope))
		return envelope.Data.Details
	}
	require.JSONEq(t, string(details(preview)), string(details(applied)))
	raw, err = os.ReadFile(article)
	require.NoError(t, err)
	require.Contains(t, string(raw), "![Public](../assets/renamed.png)")
	require.Contains(t, string(raw), "![Private](../assets/renamed.png)")
}

func TestAssetCommandsHonorCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	command := parserCommand(t, []string{"asset", "check"})
	command.SetContext(ctx)
	var stdout bytes.Buffer
	root := t.TempDir()
	application := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
	require.ErrorIs(t, executeAssetCheck(command, application, &stdout), context.Canceled)
	require.Empty(t, stdout.String())
}
