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

func TestProjectRenamePreviewReportsResolvedPaths(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(root, "drafts/alpha"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "drafts/alpha/mind.yaml"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte("projects: [drafts/alpha]\n"), 0o644))
	cmd := parserCommand(t, []string{"project", "rename"})
	require.NoError(t, cmd.ParseFlags([]string{"-n"}))
	var out bytes.Buffer
	appctx := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
	require.NoError(t, executeProjectRename(cmd, appctx, []string{"alpha", "beta"}, &out, &out))
	var reply struct {
		Data struct {
			Path    string
			Details struct{ From, To string }
		}
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &reply))
	require.Equal(t, "drafts/alpha", reply.Data.Details.From)
	require.Equal(t, "drafts/beta", reply.Data.Details.To)
	require.Equal(t, reply.Data.Path, reply.Data.Details.To)
	require.NoDirExists(t, filepath.Join(root, "drafts/beta"))
}

func TestProjectScopeFlags(t *testing.T) {
	for _, action := range []string{"index", "lint"} {
		t.Run(action, func(t *testing.T) {
			cmd := parserCommand(t, []string{"project", action})
			require.NoError(t, cmd.ParseFlags([]string{"--all"}))
			require.NoError(t, validateCommand(cmd, nil))
			cmd = parserCommand(t, []string{"project", action})
			require.NoError(t, cmd.ParseFlags([]string{"--all", "-p", "alpha"}))
			require.Error(t, validateCommand(cmd, nil))
		})
	}
	cmd := parserCommand(t, []string{"project", "lint"})
	require.NoError(t, cmd.ParseFlags([]string{"--article-drift", "--all"}))
	require.Error(t, validateCommand(cmd, nil))
}

func TestProjectScopeOverridesDefaultsOnlyWhenExplicit(t *testing.T) {
	root := t.TempDir()
	application := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
	for _, action := range []string{"index", "lint"} {
		for _, source := range []string{"file", "env"} {
			cmd := parserCommand(t, []string{"project", action})
			cmd.SetContext(withSelection(t.Context(), ResolvedSelection{ProjectOrigin: source, Project: "missing", EffectiveProjectPresent: true}))
			require.NoError(t, cmd.ParseFlags([]string{"-n"}))
			run := func() error {
				var buf bytes.Buffer
				if action == "lint" {
					return projectLintCommand(cmd, application, &buf)
				}
				return projectIndexCommand(cmd, application, &buf, &buf)
			}
			require.ErrorContains(t, run(), "missing")
			require.NoError(t, cmd.ParseFlags([]string{"--all"}))
			require.NoError(t, run())
		}
	}
}

func TestProjectRenameRejectsOverwriteFlags(t *testing.T) {
	for _, flag := range []string{"-f", "--force"} {
		cmd := parserCommand(t, []string{"project", "rename"})
		require.Error(t, cmd.ParseFlags([]string{flag}))
	}
}

func TestProjectIndexLimitsWritesToSelectedProject(t *testing.T) {
	for _, layout := range []string{"legacy", "category", "bundle"} {
		t.Run(layout, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			require.NoError(t, err)
			manifest := "schema: '1'\nprojects: [left/lab, right/lab, missing]\n# keep\n"
			require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte(manifest), 0o644))
			for _, dir := range []string{"left/lab", "right/lab"} {
				project := filepath.Join(root, dir)
				require.NoError(t, os.MkdirAll(filepath.Join(project, "docs"), 0o755))
				config := "schema: '1'\n"
				if layout != "legacy" {
					config += "content_layout: " + layout + "\n"
				} else {
					require.NoError(t, os.WriteFile(filepath.Join(project, "docs/new.md"), []byte("# Entry\n"), 0o644))
				}
				require.NoError(t, os.WriteFile(filepath.Join(project, "mind.yaml"), []byte(config), 0o644))
			}
			application := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
			for _, preview := range []bool{true, false} {
				cmd := parserCommand(t, []string{"project", "index"})
				args := []string{"-p", "./left/lab"}
				if preview {
					args = append(args, "-n")
				}
				require.NoError(t, cmd.ParseFlags(args))
				var out, diag bytes.Buffer
				require.NoError(t, projectIndexCommand(cmd, application, &out, &diag))
				require.Empty(t, diag.String())
				raw, err := os.ReadFile(filepath.Join(root, "minds.yaml"))
				require.NoError(t, err)
				require.Equal(t, manifest, string(raw))
				require.NoFileExists(t, filepath.Join(root, "right/lab/mind-index.yaml"))
				selected := filepath.Join(root, "left/lab/mind-index.yaml")
				if preview {
					require.NoFileExists(t, selected)
				} else {
					require.FileExists(t, selected)
				}
				var reply struct {
					Data struct {
						Scope, Identity string
						Count           int `json:"scanned_count"`
					}
				}
				require.NoError(t, json.Unmarshal(out.Bytes(), &reply))
				require.Equal(t, "project", reply.Data.Scope)
				require.Equal(t, "left/lab", reply.Data.Identity)
				require.Equal(t, 1, reply.Data.Count)
			}
		})
	}
}

func TestProjectIndexNeverWidensInvalidSelection(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	application := &app.Context{RepoRoot: root, CWD: root, Format: "json"}
	manifest := "schema: '1'\nprojects: [a/lab, b/lab, stale]\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "minds.yaml"), []byte(manifest), 0o644))
	for _, name := range []string{"missing", "lab", t.TempDir(), ""} {
		cmd := parserCommand(t, []string{"project", "index"})
		require.NoError(t, cmd.ParseFlags([]string{"--project", name}))
		cmd.SetContext(withSelection(t.Context(), runtimeSelection(application, CommandSpec{}, nil, app.RuntimeSettings{Project: name}, true)))
		var buf bytes.Buffer
		require.Error(t, projectIndexCommand(cmd, application, &buf, &buf), name)
		require.Empty(t, buf.String())
		raw, err := os.ReadFile(filepath.Join(root, "minds.yaml"))
		require.NoError(t, err)
		require.Equal(t, manifest, string(raw))
	}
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
