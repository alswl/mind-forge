package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestProjectListJSONDisambiguatesDuplicateNames(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [a/lab, ./lab, b/lab, projects/other]\n"), 0o644))
	var stdout, stderr bytes.Buffer
	require.NoError(t, listProjects(&cobra.Command{}, &app.Context{RepoRoot: root, Format: "json"}, &stdout, &stderr))
	require.Empty(t, stderr.String())
	type project struct{ Name, Path, Identity string }
	var listing struct {
		Data struct{ Projects []project }
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &listing))
	require.ElementsMatch(t, []project{
		{"lab", "a/lab", "a/lab"},
		{"lab", "lab", "./lab"},
		{"lab", "b/lab", "b/lab"},
		{"other", "projects/other", "other"},
	}, listing.Data.Projects)
}

func TestProjectMutationSelectorsUseTheCurrentDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	for _, path := range []string{"lab", "a/lab"} {
		require.NoError(t, os.MkdirAll(filepath.Join(root, path), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(root, path, "mind.yaml"), []byte("schema: '1'\n"), 0o644))
	}
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [./lab, a/lab]\n"), 0o644))
	application := &app.Context{RepoRoot: root, CWD: filepath.Join(root, "a"), Format: "json"}
	var stdout, stderr bytes.Buffer
	command := &cobra.Command{}
	command.Flags().Bool("dry-run", true, "")
	command.Flags().Bool("yes", true, "")
	command.Flags().Bool("force", true, "")
	require.NoError(t, executeProjectRemove(command, application, []string{"./lab"}, &stdout, &stderr))
	require.Contains(t, stdout.String(), filepath.Join(root, "a/lab"))
	require.ErrorContains(t, executeProjectRename(command, application, []string{"lab", "next"}, &stdout, &stderr), "ambiguous")
	require.ErrorContains(t, executeProjectArchive(command, application, []string{"lab"}, &stdout, &stderr), "ambiguous")
}

func TestProjectRenameDryRunChecksDestination(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "projects/lab"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "projects/lab/mind.yaml"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [lab, reserved, other/free]\n"), 0o644))
	application := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
	command := &cobra.Command{}
	command.Flags().Bool("dry-run", true, "")
	preview := func(name string) error {
		var stdout, stderr bytes.Buffer
		return executeProjectRename(command, application, []string{"projects/lab", name}, &stdout, &stderr)
	}
	require.ErrorContains(t, preview("reserved"), "already registered")
	require.ErrorContains(t, preview("projects/free"), "path separators")
	require.NoError(t, preview("free"))
	require.FileExists(t, filepath.Join(root, "projects/lab/mind.yaml"))
	require.NoDirExists(t, filepath.Join(root, "projects/free"))
}

func TestProjectSelectorHelp(t *testing.T) {
	for _, columns := range []string{"80", "120"} {
		t.Setenv("COLUMNS", columns)
		for _, path := range [][]string{nil, {"article", "index"}} {
			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), append(path, "--help"), &stdout, &stderr)
			require.Zero(t, code, stderr.String())
			require.Empty(t, stderr.String())
			help := strings.Join(strings.Fields(stdout.String()), " ")
			require.Contains(t, help, "Project name, absolute path, or path relative to cwd (e.g. ./projects/lab).")
			require.Contains(t, help, "Use repo-relative paths from the repo root.")
		}
	}
}

func TestProjectSelectorBoundaryDiagnostics(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	old := filepath.Join(dir, "old")
	root := filepath.Join(dir, "new root's $data")
	for _, repo := range []string{old, root} {
		project := filepath.Join(repo, "projects", "lab")
		for _, role := range []string{"docs", "sources", "assets"} {
			require.NoError(t, os.MkdirAll(filepath.Join(project, role), 0o755))
		}
		require.NoError(t, os.WriteFile(filepath.Join(project, "mind.yaml"), []byte("schema: '1'\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(repo, "minds.yaml"), []byte("projects: [./projects/lab]\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(project, "docs", "sample.md"), []byte("# Sample\n"), 0o644))
	}
	config := filepath.Join(dir, "runtime.toml")
	require.NoError(t, os.WriteFile(config, nil, 0o600))
	run := func(project, format string, command ...string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := []string{"--config", config, "--root", root, "--project", project, "--output", format, "--quiet=false"}
		code := Run(t.Context(), append(args, command...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	index := []string{"article", "index", "--dry-run"}
	t.Chdir(old)
	code, stdout, stderr := run("./projects/lab", "text", index...)
	require.Equal(t, 2, code)
	require.Empty(t, stdout)
	require.Contains(t, stderr, "outside the boundary root")
	require.Contains(t, stderr, "Relative project paths are resolved from the current directory.")
	quotedRoot := "'" + dir + "/new root'\"'\"'s $data'"
	require.Contains(t, stderr, "(cd "+quotedRoot+" && mf --root "+quotedRoot+" --project './projects/lab' project lint --dry-run)")
	require.Contains(t, stderr, "mf --root "+quotedRoot+" --project '"+dir+"/new root'\"'\"'s $data/projects/lab' project lint --dry-run")

	// The localized command adapter must keep the canonical message when
	// only a text hint was supplied.
	code, stdout, stderr = run("./projects/lab", "text", "mind", "list", "--lang", "zh-CN")
	require.Equal(t, 2, code)
	require.Empty(t, stdout)
	require.Contains(t, stderr, "outside the boundary root")
	require.Contains(t, stderr, "cd "+quotedRoot)

	outside := filepath.Join(old, "projects", "lab")
	for _, selector := range []string{"./projects/lab", "projects/lab", outside} {
		code, stdout, stderr = run(selector, "json", index...)
		require.Equal(t, 2, code)
		require.Empty(t, stdout)
		require.JSONEq(t, fmt.Sprintf(
			`{"status":"error","command":"mf","error":{"kind":"usage","message":%q,"hint":"use a path under the repo root"}}`,
			fmt.Sprintf("path '%s' is outside the boundary root '%s'", outside, root)), stderr)
	}
	code, stdout, stderr = run(outside, "text", index...)
	require.Equal(t, 2, code)
	require.Empty(t, stdout)
	require.Contains(t, stderr, "Choose a project inside the selected repo root.")
	require.NotContains(t, stderr, "--project '"+outside+"'")

	assertScan := func(selector string) {
		t.Helper()
		code, stdout, stderr := run(selector, "json", index...)
		require.Zero(t, code, stderr)
		require.Empty(t, stderr)
		require.Contains(t, stdout, `"scanned_count":1`)
	}
	assertScan("lab")
	inside := filepath.Join(root, "projects", "lab")
	assertScan(inside)
	lint := []string{"project", "lint", "--dry-run"}
	code, _, stderr = run(inside, "text", lint...)
	require.Zero(t, code, stderr)
	t.Chdir(root)
	assertScan("./projects/lab")
	assertScan("projects/lab")
	code, _, stderr = run("./projects/lab", "text", lint...)
	require.Zero(t, code, stderr)
}
