package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestArticleReadIdentitiesRoundTripAcrossShapes(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "lab")
	files := map[string]string{
		"minds.yaml":                  "schema: '1'\nprojects_dir: '.'\nprojects: [lab]\n",
		"lab/mind.yaml":               "schema: '1'\n",
		"lab/docs/report.md":          "# File report\n",
		"lab/docs/report/01-first.md": "# Directory report\n",
		"lab/docs/solo/01-first.md":   "# Solo directory\n",
	}
	for path, body := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(body), 0o644))
	}
	application := &app.Context{RepoRoot: root, CWD: project, Format: "json"}
	var stdout, stderr bytes.Buffer
	command := parserCommand(t, []string{"article", "list"})
	require.NoError(t, executeArticleList(command, application, nil, &stdout, &stderr))

	type articleRead struct {
		ArticlePath string `json:"article_path"`
		Path        string `json:"path"`
		Identity    string `json:"identity"`
	}
	var listing struct {
		Data struct {
			Articles []articleRead `json:"articles"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &listing))
	require.Len(t, listing.Data.Articles, 3)
	expected := map[string]string{"docs/report.md": "docs/report.md", "docs/report": "docs/report/", "docs/solo": "docs/solo"}
	for _, row := range listing.Data.Articles {
		t.Run(row.ArticlePath, func(t *testing.T) {
			require.Equal(t, row.ArticlePath, row.Path)
			require.Equal(t, expected[row.ArticlePath], row.Identity)
			stdout.Reset()
			require.NoError(t, showArticle(application, project, row.Identity, &stdout, &stderr))
			var shown struct {
				Data articleRead `json:"data"`
			}
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &shown))
			require.Equal(t, row.ArticlePath, shown.Data.ArticlePath)
			require.Equal(t, row.Identity, shown.Data.Identity)
			stdout.Reset()
			require.NoError(t, showArticle(application, project, shown.Data.Identity, &stdout, &stderr))
			require.NoError(t, json.Unmarshal(stdout.Bytes(), &shown))
			require.Equal(t, row.ArticlePath, shown.Data.ArticlePath)
		})
	}
}
