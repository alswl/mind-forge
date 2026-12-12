package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArticleDiscoveryPreservesMetadataAndDeclaredPrecedence(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\nbuild:\n  articles:\n    configured:\n      article_dir: drafts/shared\n    missing: {}\narticles:\n  configured: {article_dir: ignored}\n  compat: {article_dir: drafts/compat}\ntemplates:\n  daily:\n    pattern: outputs/{date:YYYY-MM}/{date:YYYY-MM-DD}.md\n    mode: generated\n")
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/draft:\n    title: Existing title\n    article_path: docs/draft/\n    created_at: old-created\n    updated_at: old-updated\n  docs/index-only:\n    title: Kept\n    article_path: docs/index-only.md\n")
	putContent(t, root, "docs/draft/01-opening.md", "# Unstable title\n")
	putContent(t, root, "docs/fresh-file.md", "# Ignore H1\n")
	putContent(t, root, "drafts/shared/01-first.md", "one")
	putContent(t, root, "drafts/shared/02-second.md", "two")
	putContent(t, root, "drafts/compat/compat.md", "compat")
	putContent(t, root, "outputs/2026-02/2026-02-03.md", "generated")
	config, err := ConfigFor(root)
	if err != nil {
		t.Fatal(err)
	}
	first, warnings, err := DiscoverArticles(root, config, time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 1 {
		t.Fatalf("warnings %#v", warnings)
	}
	byPath := map[string]model.Article{}
	for _, article := range *first.Articles {
		byPath[article.Path] = article
	}
	if len(byPath) != 7 {
		t.Fatalf("discovery %#v", byPath)
	}
	if got := byPath["docs/draft"]; got.Title != "Existing title" || got.CreatedAt != "old-created" || got.UpdatedAt != "old-updated" {
		t.Fatalf("metadata %#v", got)
	}
	if got := byPath["docs/fresh-file.md"]; got.Title != "fresh file" {
		t.Fatalf("title %#v", got)
	}
	if got := byPath["drafts/shared"]; got.Title != "configured" {
		t.Fatalf("declared source %#v", got)
	}
	generated := byPath["outputs/2026-02/2026-02-03.md"]
	if generated.TemplateOrigin == nil || generated.TemplateOrigin.SlotValue != "2026-02-03" {
		t.Fatalf("generated %#v", generated)
	}
	if _, ok := byPath["docs/index-only.md"]; !ok {
		t.Fatal("index-only registration lost")
	}
	second, _, err := DiscoverArticles(root, config, time.Date(2026, 3, 3, 4, 5, 6, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, article := range *second.Articles {
		if article.Path == generated.Path && article.CreatedAt != generated.CreatedAt {
			t.Fatal("unindexed generated timestamp changed")
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); !strings.Contains(string(raw), "article_path: docs/draft/") {
		t.Fatal("discovery wrote index")
	}
}

func TestGeneratedArticlePatternValidatesAndMatchesReferenceSlots(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "outputs/----/----.--.md", "text")
	config, err := ConfigFor(root)
	if err != nil {
		t.Fatal(err)
	}
	templates := map[string]model.Template{"bad": {Pattern: "out/{date:YYYY}/{date:YYYY}.md", Mode: "generated"}}
	config.Templates = &templates
	if _, err := ScanTemplateArticles(root, config); err == nil {
		t.Fatal("duplicate date slot accepted")
	}
	templates["bad"] = model.Template{Pattern: "out/{unknown:X}.md", Mode: "generated"}
	if _, err := ScanTemplateArticles(root, config); err == nil {
		t.Fatal("unknown placeholder accepted")
	}
}

func TestArticleIndexDiffPreviewAndRoleReconcile(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	original := "schema: '1'\narticles:\n  docs/gone:\n    title: Gone\n    article_path: docs/gone.md\nopaque: [keep] # literal\n"
	putContent(t, root, "mind-index.yaml", original)
	putContent(t, root, "docs/new-post/01-opening.md", "# Title\n")
	putContent(t, root, "thinking/new-post.md", "thoughts")
	preview, _, err := IndexArticles(root, true, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Details["added"].([]map[string]any)) != 1 || len(preview.Details["removed"].([]model.Article)) != 1 {
		t.Fatalf("preview %#v", preview)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); string(raw) != original {
		t.Fatal("preview wrote index")
	}
	if _, _, err := IndexArticles(root, false, time.Time{}); err != nil {
		t.Fatal(err)
	}
	index, err := store.ReadIndex(filepath.Join(root, "mind-index.yaml"), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(*index.Value.Articles) != 1 || (*index.Value.Articles)[0].Path != "docs/new-post" {
		t.Fatalf("articles %#v", index.Value.Articles)
	}
	if (*index.Value.Thinking)[0].Article != "docs/new-post" {
		t.Fatal("thinking resolved before article publication")
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); !strings.Contains(string(raw), "opaque: [keep] # literal") {
		t.Fatal("opaque metadata lost")
	}
}

func TestArticleDiffDoesNotReplaceTrailingSlashRegistration(t *testing.T) {
	path := "docs/monthly"
	articles := []model.Article{{Title: "Original", Path: path + "/", CreatedAt: "first", UpdatedAt: "last"}}
	scanned := []model.ScannedArticle{{Title: "monthly", Filename: "monthly", ArticleDir: &path, ArticlePath: &path}}
	diff := ArticleDiff(model.Index{Articles: &articles}, scanned, "docs")
	if len(diff.Added) != 0 || len(diff.Removed) != 0 {
		t.Fatalf("same article misclassified %#v", diff)
	}
}

func TestArticleIndexReportsLegacyRewriteAndAddedFile(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	sources := "sources:\n  - name: reference\n    type: file\n    path: sources/reference.md\n    added_at: '2020-03-03T00:00:00Z'\n    updated_at: '2020-04-04T00:00:00Z'\n"
	original := "schema_version: '1'\narticles:\n  - title: Retained\n    article_path: docs/old.md\n    created_at: '2020-01-01T00:00:00Z'\n" + sources
	putContent(t, root, "mind-index.yaml", original)
	putContent(t, root, "docs/old.md", "old")
	putContent(t, root, "docs/new-note.md", "new")
	putContent(t, root, "thinking/new-note.md", "thinking")
	path := filepath.Join(root, "mind-index.yaml")

	preview, _, err := IndexArticles(root, true, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, []string{"articles", "thinking"}, preview.Details["rewritten_sections"])
	addedPreview := preview.Details["added"].([]map[string]any)
	assert.Equal(t, "docs/new-note.md", addedPreview[0]["identity"])
	assert.Equal(t, "docs/new-note.md", addedPreview[0]["path"])
	assert.Equal(t, "new note", addedPreview[0]["title"])
	assert.Equal(t, "new-note", addedPreview[0]["filename"])
	thinking := preview.Details["thinking"].(map[string]any)["added"].(model.JSONArray[model.Thinking])
	assert.Equal(t, "docs/new-note.md", thinking[0].Article)
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, original, string(raw))

	applied, _, err := IndexArticles(root, false, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, []map[string]any{{"identity": "docs/new-note.md", "path": "docs/new-note.md"}}, applied.Details["added"])
	assert.Equal(t, addedPreview[0]["identity"], applied.Details["added"].([]map[string]any)[0]["identity"])
	assert.Equal(t, addedPreview[0]["path"], applied.Details["added"].([]map[string]any)[0]["path"])
	assert.Equal(t, preview.Details["rewritten_sections"], applied.Details["rewritten_sections"])
	assert.Equal(t, preview.Details["thinking"], applied.Details["thinking"])
	raw, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(raw), "articles:\n  docs/new-note:")
	assert.Contains(t, string(raw), "created_at: \"2020-01-01T00:00:00Z\"")
	assert.Contains(t, string(raw), sources)

	repeat, _, err := IndexArticles(root, true, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, []string{}, repeat.Details["rewritten_sections"])
}

func TestArticleIndexDeduplicatesEquivalentPaths(t *testing.T) {
	for _, variant := range []struct {
		name, declaration, duplicates string
	}{
		{name: "trailing registration", declaration: "docs/monthly"},
		{name: "equivalent scan and declaration", declaration: "./docs//monthly/"},
		{name: "duplicate legacy registration", declaration: "docs/monthly",
			duplicates: "  - title: Duplicate\n    article_path: ./docs//monthly\n"},
	} {
		t.Run(variant.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			putContent(t, root, "mind.yaml", "schema: '1'\nbuild:\n  articles:\n    monthly:\n      article_dir: "+variant.declaration+"\n")
			putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  - title: Original\n    article_path: docs/monthly/\n    status: published\n    created_at: first\n    updated_at: last\n"+variant.duplicates)
			putContent(t, root, "docs/monthly/01-opening.md", "opening")
			putContent(t, root, "docs/new.md", "new")

			preview, _, err := IndexArticles(root, true, time.Time{})
			require.NoError(t, err)
			assert.Equal(t, 1, preview.Details["kept_count"])
			assert.Equal(t, 2, preview.Details["scanned_count"])
			assert.Len(t, preview.Details["added"], 1)
			applied, _, err := IndexArticles(root, false, time.Time{})
			require.NoError(t, err)
			assert.Equal(t, 2, applied.Details["kept_count"])
			assert.Equal(t, 2, applied.Details["scanned_count"])
			index, err := store.ReadIndex(filepath.Join(root, "mind-index.yaml"), false)
			require.NoError(t, err)
			require.Len(t, *index.Value.Articles, 2)
			assert.Equal(t, model.Article{Title: "Original", Type: "blank", Path: "docs/monthly/", Status: "published", CreatedAt: "first", UpdatedAt: "last"}, (*index.Value.Articles)[0])
		})
	}
}

func TestArticleIndexKeepsPhysicalShapesDistinct(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\nbuild:\n  articles:\n    report:\n      article_dir: ./docs//report/\n")
	original := "schema: '1'\narticles:\n  docs/report:\n    title: Retained File\n    article_path: docs/report.md\n"
	putContent(t, root, "mind-index.yaml", original)
	putContent(t, root, "docs/report.md", "file")
	putContent(t, root, "docs/report/01-opening.md", "directory")
	putContent(t, root, "prompts/report.md", "---\narticle: docs/report.md\n---\n")

	config, err := ConfigFor(root)
	require.NoError(t, err)
	scanned, err := ScanArticleDocs(root, config)
	require.NoError(t, err)
	assert.Len(t, scanned, 2)
	items, _, err := ListArticleItems(root)
	require.NoError(t, err)
	assert.Len(t, items, 2)
	shown, _, err := ShowArticle(root, "docs/report.md")
	assert.NoError(t, err)
	assert.Equal(t, "Retained File", shown.Article.Title)
	_, _, err = ShowArticle(root, "docs/report")
	assert.ErrorContains(t, err, "ambiguous")
	shown, _, err = ShowArticle(root, "docs/report/")
	assert.NoError(t, err)
	assert.Equal(t, "blocked", ArticleContentKind(root, shown.Article.Path))

	for _, dryRun := range []bool{true, false} {
		_, _, err := IndexArticles(root, dryRun, time.Time{})
		assert.ErrorContains(t, err, "article index key")
		assert.ErrorContains(t, err, "docs/report.md")
		assert.ErrorContains(t, err, "docs/report")
		raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
		require.NoError(t, err)
		assert.Equal(t, original, string(raw))
	}
}

func TestArticleIndexReplacesStalePhysicalShape(t *testing.T) {
	for _, variant := range []struct{ old, new, content string }{
		{old: "docs/report.md", new: "docs/report", content: "docs/report/01-opening.md"},
		{old: "docs/report/", new: "docs/report.md", content: "docs/report.md"},
	} {
		t.Run(variant.new, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			putContent(t, root, "mind.yaml", "schema: '1'\n")
			original := "schema: '1'\narticles:\n  docs/report:\n    title: Stale Title\n    article_path: " + variant.old + "\n    status: published\n"
			putContent(t, root, "mind-index.yaml", original)
			putContent(t, root, variant.content, "new shape")
			indexPath := filepath.Join(root, "mind-index.yaml")

			preview, _, err := IndexArticles(root, true, time.Time{})
			require.NoError(t, err)
			assert.Len(t, preview.Details["added"], 1)
			assert.Len(t, preview.Details["removed"], 1)
			assert.Equal(t, 0, preview.Details["kept_count"])
			raw, err := os.ReadFile(indexPath)
			require.NoError(t, err)
			assert.Equal(t, original, string(raw))

			applied, _, err := IndexArticles(root, false, time.Time{})
			require.NoError(t, err)
			assert.Equal(t, []map[string]any{{"identity": variant.new, "path": variant.new}}, applied.Details["added"])
			assert.Equal(t, []map[string]any{{"identity": variant.old, "path": variant.old}}, applied.Details["removed"])
			index, err := store.ReadIndex(indexPath, false)
			require.NoError(t, err)
			require.Len(t, *index.Value.Articles, 1)
			article := (*index.Value.Articles)[0]
			assert.Equal(t, variant.new, article.Path)
			assert.Equal(t, "report", article.Title)
			assert.Equal(t, model.ArticleStatusDraft, article.Status)
		})
	}
}

func TestArticleIndexReportsSupplementalAdditions(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\nbuild:\n  articles:\n    ghost: {}\ntemplates:\n  daily:\n    pattern: reports/{date:YYYY-MM-DD}.md\n    mode: generated\n")
	original := "schema: '1'\n"
	putContent(t, root, "mind-index.yaml", original)
	putContent(t, root, "docs/first-note.md", "scanned")
	putContent(t, root, "reports/2026-02-03.md", "generated")

	preview, warnings, err := IndexArticles(root, true, time.Time{})
	require.NoError(t, err)
	assert.Len(t, warnings, 1)
	assert.Equal(t, 1, preview.Details["scanned_count"])
	added := preview.Details["added"].([]map[string]any)
	if assert.Len(t, added, 3) {
		assert.Equal(t, "first-note", added[0]["filename"])
		assert.Equal(t, "docs/first-note.md", added[0]["identity"])
		assert.Equal(t, "docs", added[0]["article_dir"])
		assert.Equal(t, "first note", added[0]["title"])
		assert.NotContains(t, added[0], "article_path")
		assert.Equal(t, "docs/ghost.md", added[1]["article_path"])
		assert.Equal(t, "reports/2026-02-03.md", added[2]["article_path"])
	}
	raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	require.NoError(t, err)
	assert.Equal(t, original, string(raw))

	applied, _, err := IndexArticles(root, false, time.Time{})
	require.NoError(t, err)
	assert.Equal(t, 3, applied.Details["kept_count"])
	assert.Equal(t, 1, applied.Details["scanned_count"])
	assert.Equal(t, []map[string]any{
		{"identity": "docs/first-note.md", "path": "docs/first-note.md"},
		{"identity": "docs/ghost.md", "path": "docs/ghost.md"},
		{"identity": "reports/2026-02-03.md", "path": "reports/2026-02-03.md"},
	}, applied.Details["added"])
	repeat, _, err := IndexArticles(root, true, time.Time{})
	require.NoError(t, err)
	assert.Empty(t, repeat.Details["added"])
	assert.Empty(t, repeat.Details["rewritten_sections"])
}
