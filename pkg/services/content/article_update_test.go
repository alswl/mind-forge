package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/require"
)

func TestArticleUpdatePreviewAndAssociatedPrompt(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/draft:\n    title: Old\n    article_path: docs/draft.md\n    updated_at: previous\n")
	putContent(t, root, "docs/draft.md", "# Author title\n")
	putContent(t, root, "prompts/draft.md", "---\ntitle: Old\narticle: docs/draft.md\n---\nPrompt body\n")
	title, status := "  New  ", "published"
	before, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	preview, err := UpdateArticle(root, "Old", ArticleUpdateOptions{Title: &title, Status: &status, DryRun: true})
	if err != nil || preview.Article.Title != "Old" || preview.Article.Status != "draft" {
		t.Fatalf("preview %#v %v", preview, err)
	}
	if after, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); string(after) != string(before) {
		t.Fatal("preview wrote index")
	}
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	report, err := UpdateArticle(root, "docs/draft.md", ArticleUpdateOptions{Title: &title, Status: &status, Now: now})
	if err != nil || report.Article.Title != "New" || report.Article.Status != "published" || report.Article.UpdatedAt != "2026-02-03T04:05:06Z" {
		t.Fatalf("update %#v %v", report, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "docs/draft.md")); string(raw) != "# Author title\n" {
		t.Fatal("author body changed")
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "prompts/draft.md")); string(raw) != "---\ntitle: New\narticle: docs/draft.md\n---\nPrompt body\n" {
		t.Fatalf("prompt %q", raw)
	}
	if _, err := UpdateArticle(root, "New", ArticleUpdateOptions{}); err == nil {
		t.Fatal("empty update accepted")
	}
	empty := " \n"
	if _, err := UpdateArticle(root, "New", ArticleUpdateOptions{Title: &empty}); err == nil {
		t.Fatal("empty title accepted")
	}
}

func TestLegacyArticleStatusRoundTripsThroughIndexRefresh(t *testing.T) {
	root := canonicalPath(t.TempDir())
	const source = "# Synthetic note\n"
	const index = "schema: '1'\narticles:\n  docs/example:\n    title: Synthetic note\n    article_path: docs/example.md\n    type: arch\n    created_at: original\n"
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "mind-index.yaml", index)
	putContent(t, root, "docs/example.md", source)
	putContent(t, root, "docs/unregistered.md", "# Unregistered\n")
	indexPath := filepath.Join(root, "mind-index.yaml")
	completed, invalid := "completed", "archived"
	_, err := UpdateArticle(root, "docs/example.md", ArticleUpdateOptions{Status: &completed, DryRun: true})
	require.NoError(t, err)
	_, err = UpdateArticle(root, "docs/example.md", ArticleUpdateOptions{Status: &invalid})
	require.ErrorContains(t, err, "invalid status")
	raw, err := os.ReadFile(indexPath)
	require.NoError(t, err)
	require.Equal(t, index, string(raw))

	config, err := ConfigFor(root)
	require.NoError(t, err)
	for _, status := range []string{"completed", "abandoned", "published", "draft"} {
		update, err := UpdateArticle(root, "docs/example.md", ArticleUpdateOptions{Status: &status})
		require.NoError(t, err)
		document, err := store.ReadIndex(indexPath, false)
		require.NoError(t, err)
		discovered, _, err := DiscoverArticles(root, config, time.Time{})
		require.NoError(t, err)
		require.NoError(t, document.Write(indexPath, discovered, false))
		shown, _, err := ShowArticle(root, "docs/example.md")
		require.NoError(t, err)
		require.Equal(t, update.Article, shown.Article)
		require.Equal(t, "original", shown.Article.CreatedAt)
		require.Equal(t, "arch", shown.Article.Type)
		result, err := ListArticlesByStatus(root, root, nil, &status, nil)
		require.NoError(t, err)
		if status == "draft" {
			require.Len(t, result.Items, 2)
		} else {
			require.Len(t, result.Items, 1)
			require.Equal(t, shown.Article, result.Items[0].Article)
		}
	}
	raw, err = os.ReadFile(filepath.Join(root, "docs/example.md"))
	require.NoError(t, err)
	require.Equal(t, source, string(raw))
}

func TestArticleUpdatePreservesPromptYAML(t *testing.T) {
	for _, tc := range []struct {
		name, front, want string
		refuse            bool
	}{
		{"quoted", "article: docs/demo.md # target\n\"title\": 'Old' # keep", "article: docs/demo.md # target\n\"title\": 'New' # keep", false},
		{"blank", "title: # placeholder", "title: New # placeholder", false},
		{"unsupported target", "article: [docs/else.md]\ntitle: Old", "article: [docs/else.md]\ntitle: Old", false},
		{"alias", "article: docs/demo.md # target\ntitle: &label Old\nsummary: *label", "", true},
		{"anchored block", "article: docs/demo.md\ntitle: &label |-\n  Old\nsummary: *label", "", true},
		{"multiline", "article: docs/demo.md\ntitle: |\n  First\n  Second", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			const index = "schema: '1'\narticles:\n  docs/demo: {title: Old, article_path: docs/demo.md}\n"
			putContent(t, root, "mind-index.yaml", index)
			wrap := func(front string) string { return "---\n" + front + "\n---\ntitle: body\n" }
			putContent(t, root, "prompts/demo.md", wrap(tc.front))
			title := "New"
			for _, preview := range []bool{true, false} {
				_, err := UpdateArticle(root, "Old", ArticleUpdateOptions{Title: &title, DryRun: preview})
				if tc.refuse {
					require.ErrorContains(t, err, "cannot safely update")
				} else {
					require.NoError(t, err)
				}
				want := tc.want
				if preview || tc.refuse {
					want = tc.front
					raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
					require.NoError(t, err)
					require.Equal(t, index, string(raw))
				}
				raw, err := os.ReadFile(filepath.Join(root, "prompts/demo.md"))
				require.NoError(t, err)
				require.Equal(t, wrap(want), string(raw))
			}
		})
	}
}

func TestArticleUpdateRetainsLegacyIndexRendering(t *testing.T) {
	root := canonicalPath(t.TempDir())
	index := "schema: '1'\narticles:\n" +
		"  - title: Directory\n    article_path: docs/report/\n" +
		"  - title: File\n    article_path: docs/report.md\n" +
		"  - title: Literal path\n    article_path: ./docs//other.md/\n"
	prompt := "---\ntitle: File\n---\n"
	putContent(t, root, "mind-index.yaml", index)
	putContent(t, root, "prompts/report.md", prompt)
	indexPath := filepath.Join(root, "mind-index.yaml")
	promptPath := filepath.Join(root, "prompts/report.md")
	title := "Updated File"

	_, err := UpdateArticle(root, "docs/report.md", ArticleUpdateOptions{Title: &title, DryRun: true})
	require.NoError(t, err)
	raw, err := os.ReadFile(indexPath)
	require.NoError(t, err)
	require.Equal(t, index, string(raw))
	raw, err = os.ReadFile(promptPath)
	require.NoError(t, err)
	require.Equal(t, prompt, string(raw))

	_, updateErr := UpdateArticle(root, "docs/report.md", ArticleUpdateOptions{Title: &title})
	raw, err = os.ReadFile(promptPath)
	require.NoError(t, err)
	require.Equal(t, prompt, string(raw), "unbound shared-stem prompt must stay unchanged")
	require.NoError(t, updateErr, "legacy index rendering must accept the existing sequence after updating the prompt")
	raw, err = os.ReadFile(indexPath)
	require.NoError(t, err)
	require.Contains(t, string(raw), "article_path: ./docs//other.md/\n")
	document, err := store.ReadIndex(indexPath, false)
	require.NoError(t, err)
	require.Len(t, *document.Value.Articles, 3)
	require.Equal(t, "Directory", (*document.Value.Articles)[0].Title)
	require.Equal(t, "docs/report.md", (*document.Value.Articles)[1].Path)
	require.Equal(t, title, (*document.Value.Articles)[1].Title)
}

func TestArticleShowUpdateSelectors(t *testing.T) {
	for _, variant := range []struct {
		name, selector, wantPath              string
		directory, registered, duplicateTitle bool
		candidates                            []string
	}{
		{name: "without extension", selector: "docs/note", wantPath: "docs/note.md"},
		{name: "bare slug", selector: "note", wantPath: "docs/note.md"},
		{name: "explicit file", selector: "./docs/note.md", wantPath: "docs/note.md", directory: true, registered: true},
		{name: "explicit directory", selector: "docs/note/", wantPath: "docs/note/", directory: true, registered: true},
		{name: "unindexed directory collision", selector: "docs/note", directory: true, candidates: []string{"docs/note.md", "docs/note/"}},
		{name: "registered slug collision", selector: "note", directory: true, registered: true, candidates: []string{"docs/note.md", "docs/note/"}},
		{name: "duplicate title", selector: "Shared title", duplicateTitle: true, candidates: []string{"docs/note.md", "docs/other.md"}},
		{name: "explicit path with duplicate title", selector: "docs/other.md", wantPath: "docs/other.md", duplicateTitle: true},
	} {
		t.Run(variant.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			index := "schema: '1'\narticles:\n  - title: Shared title\n    article_path: docs/note.md\n    custom: keep\n" +
				"  - title: Other title\n    article_path: docs/other.md\n    status: published\n"
			if variant.duplicateTitle {
				index = strings.Replace(index, "Other title", "Shared title", 1)
			}
			const sourceSection = "sources:\n  # source comment\n  - name: sentinel\n    type: file\n"
			if variant.registered {
				index += "  - title: Directory title\n    article_path: docs/note/\n"
			}
			index += sourceSection
			const prompt = "---\r\ntitle: Shared title\r\narticle: docs/note.md\r\n---\r\nKeep this body\r\n"
			files := map[string]string{
				"mind.yaml":       "schema: '1'\n",
				"mind-index.yaml": index,
				"docs/note.md":    "# File body\n",
				"docs/other.md":   "# Other body\n",
				"prompts/note.md": prompt,
			}
			if variant.directory {
				files["docs/note/01-opening.md"] = "# Directory body\n"
			}
			for path, body := range files {
				putContent(t, root, path, body)
			}
			unchanged := func() {
				t.Helper()
				for path, before := range files {
					raw, err := os.ReadFile(filepath.Join(root, path))
					require.NoError(t, err)
					require.Equal(t, before, string(raw), path)
				}
			}
			shown, _, showErr := ShowArticle(root, variant.selector)
			unchanged()
			title := "Revised"
			preview, previewErr := UpdateArticle(root, variant.selector, ArticleUpdateOptions{Title: &title, DryRun: true})
			unchanged()
			update, updateErr := UpdateArticle(root, variant.selector, ArticleUpdateOptions{Title: &title})
			if len(variant.candidates) != 0 {
				unchanged()
				for _, err := range []error{showErr, previewErr, updateErr} {
					require.ErrorContains(t, err, "ambiguous")
					for _, path := range variant.candidates {
						require.ErrorContains(t, err, path)
					}
				}
				return
			}
			require.NoError(t, showErr)
			require.NoError(t, previewErr)
			require.NoError(t, updateErr)
			require.Equal(t, filepath.Clean(variant.wantPath), filepath.Clean(shown.Article.Path))
			require.Equal(t, variant.wantPath, preview.Article.Path)
			require.Equal(t, variant.wantPath, update.Article.Path)
			indexPath := filepath.Join(root, "mind-index.yaml")
			document, err := store.ReadIndex(indexPath, false)
			require.NoError(t, err)
			expected := map[string]string{"docs/note.md": "Shared title", "docs/other.md": "Other title"}
			if variant.registered {
				expected["docs/note/"] = "Directory title"
			}
			if variant.duplicateTitle {
				expected["docs/other.md"] = "Shared title"
			}
			expected[variant.wantPath] = title
			actual := map[string]string{}
			for _, article := range *document.Value.Articles {
				actual[article.Path] = article.Title
			}
			require.Len(t, *document.Value.Articles, len(expected))
			require.Equal(t, expected, actual)
			raw, err := os.ReadFile(indexPath)
			require.NoError(t, err)
			require.Contains(t, string(raw), sourceSection)
			require.Contains(t, string(raw), "articles:\n  - title: ")
			require.Contains(t, string(raw), "custom: keep")
			delete(files, "mind-index.yaml")
			if variant.wantPath == "docs/note.md" {
				files["prompts/note.md"] = strings.Replace(prompt, "title: Shared title", "title: Revised", 1)
			}
			unchanged()
		})
	}
}

func TestArticleUpdateRetainsMappingKeysAndAliasValues(t *testing.T) {
	root := canonicalPath(t.TempDir())
	const before = "schema: '1'\narticles:\n" +
		"  file-key: {title: Original file, article_path: docs/report.md, custom: &value original}\n" +
		"  directory-key: {title: Original directory, article_path: docs/report/, custom: *value}\n" +
		"metadata: {custom: *value}\n"
	putContent(t, root, "mind-index.yaml", before)
	title := "Revised directory"
	status := "completed"
	now := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	_, err := UpdateArticle(root, "docs/report/", ArticleUpdateOptions{Title: &title, Status: &status, Now: now})
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	require.NoError(t, err)
	require.Contains(t, string(raw), "file-key: {title: Original file, article_path: docs/report.md, custom: original}")
	require.Contains(t, string(raw), "directory-key: {title: Revised directory, article_path: docs/report/, custom: original, status: completed")
	require.Contains(t, string(raw), "metadata: {custom: original}")
	document, err := store.DecodeIndex(raw, "mind-index.yaml", false)
	require.NoError(t, err)
	require.Len(t, *document.Value.Articles, 2)
	require.Equal(t, title, (*document.Value.Articles)[1].Title)
	require.Equal(t, status, (*document.Value.Articles)[1].Status)
}

func TestArticleUpdateRefusesToCollapseDuplicateArticlesSections(t *testing.T) {
	root := canonicalPath(t.TempDir())
	const before = "schema: '1'\narticles:\n" +
		"  - {title: First, article_path: docs/first.md}\n" +
		"articles:\n  - {title: Second, article_path: docs/second.md}\n"
	putContent(t, root, "mind-index.yaml", before)
	title := "Revised"
	_, err := UpdateArticle(root, "docs/second.md", ArticleUpdateOptions{Title: &title})
	require.ErrorContains(t, err, "duplicate articles sections")
	raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	require.NoError(t, err)
	require.Equal(t, before, string(raw))
}
