package content

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArticleIndexMigratesEmptyLegacyRolesOnce(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	const keep = "schema: '1'\ncustom: {keep: yes} # unchanged\n"
	const original = keep + "prompts: active\nthinking: active\n"
	putContent(t, root, "mind-index.yaml", original)
	require.NoError(t, os.Mkdir(filepath.Join(root, "prompts"), 0o755))

	for _, step := range []struct {
		preview bool
		want    string
		changed []string
	}{
		{true, original, []string{"prompts", "thinking"}},
		{false, keep, []string{"prompts", "thinking"}},
		{false, keep, []string{}},
	} {
		report, _, err := IndexArticles(root, step.preview, time.Time{})
		require.NoError(t, err)
		assert.Equal(t, step.changed, report.Details["rewritten_sections"])
		raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
		require.NoError(t, err)
		assert.Equal(t, step.want, string(raw))
	}
	require.NoDirExists(t, filepath.Join(root, "thinking"))
}

func TestArticleIndexDoesNotReformatAbsentRoles(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	const original = "{schema: '1',  custom: keep} # literal\n"
	putContent(t, root, "mind-index.yaml", original)
	report, _, err := IndexArticles(root, false, time.Time{})
	require.NoError(t, err)
	require.Empty(t, report.Details["rewritten_sections"])
	raw, err := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	require.NoError(t, err)
	require.Equal(t, original, string(raw))
}

func TestArticleIndexUsesSameRoleBindingsAsDriftCheck(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "docs/demo.md", "# Demo\n")
	putContent(t, root, "prompts/demo.md", "---\r\n\"article\": docs/demo.md\r\nmode: research # context\r\n---\r\narticle: ignored\r\n")
	putContent(t, root, "thinking/notes.md", "---\narticle: 'docs/demo.md' # target\n---\n")
	_, _, err := IndexArticles(root, false, time.Time{})
	require.NoError(t, err)
	prompts, err := PromptProjection(root)
	require.NoError(t, err)
	require.Len(t, prompts, 1)
	assert.Equal(t, "docs/demo.md", prompts[0].Article)
	mode := "research"
	assert.Equal(t, &mode, prompts[0].Mode)
	thoughts, err := ThinkingProjection(root)
	require.NoError(t, err)
	require.Len(t, thoughts, 1)
	assert.Equal(t, "docs/demo.md", thoughts[0].Article)
	issues, err := lintArticleDrift(t.Context(), root, root)
	require.NoError(t, err)
	assert.Empty(t, issues)
	report, _, err := IndexArticles(root, true, time.Time{})
	require.NoError(t, err)
	assert.Empty(t, report.Details["rewritten_sections"])
}

func TestArticleTitleLeavesPromptBoundElsewhereUntouched(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "docs/demo.md", "# Demo\n")
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/demo: {title: Demo, article_path: docs/demo.md}\n")
	const prompt = "---\n\"article\": docs/other.md\ntitle: Other\n---\nDraft\n"
	putContent(t, root, "prompts/demo.md", prompt)
	title := "Updated"
	_, err := UpdateArticle(root, "docs/demo.md", ArticleUpdateOptions{Title: &title})
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join(root, "prompts/demo.md"))
	require.NoError(t, err)
	require.Equal(t, prompt, string(raw))
}

func TestThinkingProjectionRespectsStemAndExplicitEmptyTarget(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "docs/demo.md", "# Demo\n")
	putContent(t, root, "docs/empty.md", "# Empty\n")
	putContent(t, root, "thinking/demo.md", "---\narticle: demo\n---\n")
	putContent(t, root, "thinking/empty.md", "---\narticle: # no target yet\n---\n")
	_, _, err := IndexArticles(root, false, time.Time{})
	require.NoError(t, err)
	thoughts, err := ThinkingProjection(root)
	require.NoError(t, err)
	require.Len(t, thoughts, 2)
	assert.Equal(t, "docs/demo.md", thoughts[0].Article)
	assert.Empty(t, thoughts[1].Article)
	issues, err := lintArticleDrift(t.Context(), root, root)
	require.NoError(t, err)
	assert.Empty(t, issues)
}

func TestMovedRoleBindingsSurviveRenameAndConversion(t *testing.T) {
	root := canonicalPath(t.TempDir())
	project := mutationProject(t, root, "alpha")
	putContent(t, project, "docs/old.md", "# Old\n")
	putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n  docs/old: {title: Old, article_path: docs/old.md}\n")
	header := func(target string) string {
		return "---\r\n\"article\": '" + target + "' # keep\r\n---\r\narticle: docs/old.md\r\n"
	}
	for _, role := range []string{"prompts", "thinking"} {
		putContent(t, project, role+"/old.md", header("docs/old.md"))
	}
	putContent(t, project, "thinking/other.md", header("docs/unrelated.md"))
	renamed, err := PlanArticleRename(root, project, "Old", "new", false, false, time.Time{})
	require.NoError(t, err)
	items, err := InspectArticleConversions(root, project, []string{"docs/old.md"}, "to_directory", false)
	require.NoError(t, err)
	require.Len(t, items, 1)
	converted, err := PlanArticleConversion(root, project, items[0], time.Time{})
	require.NoError(t, err)
	for _, tc := range []struct {
		mutation     ContentMutation
		stem, target string
	}{{renamed, "new", "docs/new.md"}, {converted, "old", items[0].TargetPath}} {
		after := tc.mutation.Plan.After
		for _, role := range []string{"prompts", "thinking"} {
			assert.Equal(t, header(tc.target), string(after["alpha/"+role+"/"+tc.stem+".md"].Bytes))
		}
		index, err := store.DecodeIndex(after["alpha/mind-index.yaml"].Bytes, "planned", false)
		require.NoError(t, err)
		require.NotNil(t, index.Value.Prompts)
		require.NotNil(t, index.Value.Thinking)
		assert.Equal(t, tc.target, (*index.Value.Prompts)[0].Article)
		targets := map[string]string{}
		for _, thought := range *index.Value.Thinking {
			targets[thought.Path] = thought.Article
		}
		assert.Equal(t, tc.target, targets["thinking/"+tc.stem+".md"])
		assert.Equal(t, "docs/unrelated.md", targets["thinking/other.md"])
	}
}

func TestRoleFieldUsesAliasValueInsteadOfAnchorName(t *testing.T) {
	article, _ := ParseRoleFrontMatter("---\nkey: &article notes\n*article : docs/demo.md\n---\n")
	require.Empty(t, article)
	article, _ = ParseRoleFrontMatter("---\nkey: &label article\n*label : docs/demo.md\n---\n")
	require.Equal(t, "docs/demo.md", article)
}

func TestPromptTitleDoesNotGuessAmbiguousOwnership(t *testing.T) {
	for _, tc := range []struct{ name, front string }{
		{"explicit key", "? article\n: docs/other.md\n\"title\": Other"},
		{"merge key", "<<: {article: docs/other.md}\n\"title\": Other"},
		{"duplicate target", "article: docs/other.md\narticle: docs/demo.md\n\"title\": Other"},
		{"duplicate title", "title: First\n\"title\": Other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := canonicalPath(t.TempDir())
			putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/demo: {title: Demo, article_path: docs/demo.md}\n")
			prompt := "---\n" + tc.front + "\n---\nDraft\n"
			putContent(t, root, "prompts/demo.md", prompt)
			title := "Updated"
			report, err := UpdateArticle(root, "docs/demo.md", ArticleUpdateOptions{Title: &title})
			require.NoError(t, err)
			require.Equal(t, title, report.Article.Title)
			raw, err := os.ReadFile(filepath.Join(root, "prompts/demo.md"))
			require.NoError(t, err)
			require.Equal(t, prompt, string(raw))
		})
	}
}

func TestArticleConversionRebindsNestedPrompt(t *testing.T) {
	root := canonicalPath(t.TempDir())
	project := mutationProject(t, root, "alpha")
	putContent(t, project, "docs/nested/demo.md", "# Demo\n")
	putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n  demo: {title: Demo, article_path: docs/nested/demo.md}\n")
	putContent(t, project, "prompts/nested/demo.md", "---\narticle: docs/nested/demo.md\n---\n")
	items, err := InspectArticleConversions(root, project, []string{"docs/nested/demo.md"}, "to_directory", false)
	require.NoError(t, err)
	require.Len(t, items, 1)
	converted, err := PlanArticleConversion(root, project, items[0], time.Time{})
	require.NoError(t, err)
	require.Equal(t, "---\narticle: docs/nested/demo\n---\n", string(converted.Plan.After["alpha/prompts/nested/demo.md"].Bytes))
}

func TestRoleIndexReparsesBindingsAndPreservesExistingTimes(t *testing.T) {
	root := canonicalPath(t.TempDir())
	before := "schema: '1'\narticles:\n  docs/draft:\n    title: Draft\n    article_path: docs/draft.md\nprompts:\n  draft: {path: prompts/draft.md, article: old, updated_at: old-time}\n  missing: {path: prompts/missing.md, article: '', updated_at: previous}\nopaque: {keep: literal}\n"
	putContent(t, root, "mind-index.yaml", before)
	putContent(t, root, "prompts/draft.md", "---\narticle: 'docs/draft.md'\nmode: research\n")
	putContent(t, root, "thinking/draft.md", "no frontmatter required")
	preview, err := ReconcilePrompts(root, true)
	if err != nil || preview.KeptCount != 1 || len(preview.Removed) != 1 {
		t.Fatalf("preview %#v %v", preview, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); string(raw) != before {
		t.Fatal("preview wrote index")
	}
	if _, err := ReconcilePrompts(root, false); err != nil {
		t.Fatal(err)
	}
	if _, err := ReconcileThinking(root, false); err != nil {
		t.Fatal(err)
	}
	index, err := store.ReadIndex(filepath.Join(root, "mind-index.yaml"), false)
	if err != nil {
		t.Fatal(err)
	}
	prompt := (*index.Value.Prompts)[0]
	if prompt.Article != "docs/draft.md" || prompt.Mode == nil || *prompt.Mode != "research" || prompt.UpdatedAt != "old-time" {
		t.Fatalf("prompt %#v", prompt)
	}
	if entry := (*index.Value.Thinking)[0]; entry.Article != "docs/draft.md" {
		t.Fatalf("thinking %#v", entry)
	}
}

func TestThinkingIndexUsesExplicitArticleThenFilenameFallback(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/amber-file: {title: Amber, article_path: docs/amber-file.md}\n  docs/blue-file: {title: Blue, article_path: docs/blue-file.md}\n")
	putContent(t, root, "thinking/amber-file.md", "No front matter: same-name binding.\n")
	putContent(t, root, "thinking/notes.md", "---\narticle: docs/blue-file.md\n---\nExplicit binding.\n")

	preview, err := ReconcileThinking(root, true)
	require.NoError(t, err)
	require.Len(t, preview.Added, 2)
	assert.Equal(t, "docs/amber-file.md", preview.Added[0].Article)
	assert.Equal(t, "docs/blue-file.md", preview.Added[1].Article)

	_, err = ReconcileThinking(root, false)
	require.NoError(t, err)
	index, err := store.ReadIndex(filepath.Join(root, "mind-index.yaml"), false)
	require.NoError(t, err)
	require.Len(t, *index.Value.Thinking, 2)
	assert.Equal(t, "docs/amber-file.md", (*index.Value.Thinking)[0].Article)
	assert.Equal(t, "docs/blue-file.md", (*index.Value.Thinking)[1].Article)
}

func TestPromptFrontMatterIsTolerantAndDoesNotInterpretMarkdownBody(t *testing.T) {
	cases := []struct{ body, article, mode string }{
		{"no frontmatter\narticle: docs/body.md\n", "", ""},
		{"---\narticle: 'docs/draft.md'\nmode: ' research '\n---\narticle: docs/body.md\n", "docs/draft.md", "research"},
		{"---\r\narticle: docs/open.md\r\nmode: unknown\r\n", "docs/open.md", ""},
		{"--- \narticle: docs/not-front.md\n", "", ""},
		{"---\n article: docs/indented.md\n---\n", "", ""},
		{"---\n? article\n: docs/demo.md\n? mode\n: research\n---\n", "docs/demo.md", "research"},
	}
	for _, c := range cases {
		article, mode := ParsePromptFrontMatter(c.body)
		got := ""
		if mode != nil {
			got = *mode
		}
		if article != c.article || got != c.mode {
			t.Errorf("%q: %q %q", c.body, article, got)
		}
	}
}

func TestRoleProjectionsUseOnlyStoredIndexAndStablePathOrder(t *testing.T) {
	root := canonicalPath(t.TempDir())
	index := "schema: '1'\nprompts:\n  z: {path: prompts/z.md, article: docs/z.md, updated_at: z-time}\n  a: {path: prompts/a.md, article: docs/a.md, mode: research, updated_at: a-time}\nthinking:\n  z: {path: thinking/z.md, article: docs/z.md, updated_at: z-time}\n  a: {path: thinking/a.md, article: docs/a.md, updated_at: a-time}\n"
	putContent(t, root, "mind-index.yaml", index)
	putContent(t, root, "prompts/unindexed.md", "---\narticle: docs/new.md\n---\n")
	prompts, err := PromptProjection(root)
	if err != nil || len(prompts) != 2 || prompts[0].Path != "prompts/a.md" || prompts[1].Path != "prompts/z.md" {
		t.Fatalf("prompts %#v %v", prompts, err)
	}
	thinking, err := ThinkingProjection(root)
	if err != nil || len(thinking) != 2 || thinking[0].Path != "thinking/a.md" {
		t.Fatalf("thinking %#v %v", thinking, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); string(raw) != index {
		t.Fatal("projection read wrote index")
	}
	empty := canonicalPath(t.TempDir())
	if items, err := PromptProjection(empty); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("empty %#v %v", items, err)
	}
	if _, err := os.Stat(filepath.Join(empty, "mind-index.yaml")); !os.IsNotExist(err) {
		t.Fatal("projection read created index")
	}
}

func TestRoleReconcileDoesNotMaterializeOptionalDirectories(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind-index.yaml", "schema: '1'\n")
	for _, dryRun := range []bool{true, false} {
		if _, err := ReconcilePrompts(root, dryRun); err != nil {
			t.Fatal(err)
		}
		if _, err := ReconcileThinking(root, dryRun); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"prompts", "thinking"} {
			if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
				t.Fatalf("optional %s materialized: %v", dir, err)
			}
		}
	}
}
