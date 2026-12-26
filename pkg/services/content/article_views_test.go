package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/stretchr/testify/require"
)

func TestArticleListChecksUnregisteredProjectPaths(t *testing.T) {
	for _, link := range []string{"projects", "projects/beta"} {
		t.Run(link, func(t *testing.T) {
			root, other := canonicalPath(t.TempDir()), canonicalPath(t.TempDir())
			putContent(t, root, "minds.yaml", "schema: '1'\nprojects: []\n")
			target := other
			if link == "projects/beta" {
				putContent(t, other, "beta/mind.yaml", "schema: '1'\n")
				putContent(t, other, "beta/docs/foreign.md", "# Foreign\n")
				require.NoError(t, os.Mkdir(filepath.Join(root, "projects"), 0o755))
				target = filepath.Join(other, "beta")
			}
			require.NoError(t, os.Symlink(target, filepath.Join(root, link)))
			list, err := ListArticlesRequest(root, root, nil, nil)
			require.ErrorIs(t, err, store.ErrOutsideBoundary)
			require.Empty(t, list.Items)
		})
	}
}

func TestArticleBindingsUseIndexAuthorityAndStableDuplicatePrimary(t *testing.T) {
	mode := "editorial"
	articles := []model.Article{{Path: "docs/draft.md"}}
	prompts := []model.Prompt{{Path: "prompts/z.md", Article: "docs/draft.md", Mode: &mode}, {Path: "prompts/a.md", Article: "docs/draft.md"}, {Path: "prompts/orphan.md", Article: "docs/missing.md"}}
	thoughts := []model.Thinking{{Path: "thinking/draft.md", Article: "wrong-binding", UpdatedAt: "time"}}
	byPath, byKey := articleBindings(model.Index{Articles: &articles, Prompts: &prompts, Thinking: &thoughts})
	view := byPath["docs/draft.md"]
	if view == nil || view.Path != "prompts/a.md" || view.BindingStatus != "duplicate" || strings.Join(view.Conflicts, ",") != "prompts/a.md,prompts/z.md" {
		t.Fatalf("duplicates %#v", view)
	}
	if orphan := byPath["docs/missing.md"]; orphan == nil || orphan.BindingStatus != "orphan" {
		t.Fatalf("orphan %#v", orphan)
	}
	if thought := articleThinkingView(byKey, "docs/draft.md"); thought != nil {
		t.Fatalf("explicit mismatched target was rebound by filename: %#v", thought)
	}
	if thought := articleThinkingView(byKey, "wrong-binding"); thought == nil || thought.Path != "thinking/draft.md" {
		t.Fatalf("explicit target lookup %#v", thought)
	}
}

func TestArticleShowAndUpdateRejectPathSubstrings(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/monthly:\n    title: Monthly Title\n    article_path: docs/monthly.md\n")
	putContent(t, root, "docs/monthly.md", "# Body title\n")
	before, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml"))
	items, _, err := ListArticleItems(root)
	if err != nil || len(items) != 1 {
		t.Fatalf("list %#v %v", items, err)
	}
	item := items[0]
	if item.Data["content_kind"] != "single_file" || item.Data["identity"] != "docs/monthly.md" || item.Data["article_dir"] != "docs/monthly" || item.Mtime == 0 {
		t.Fatalf("list item %#v", item)
	}
	for _, selector := range []string{"docs/monthly.md", "monthly", "Monthly Title"} {
		shown, _, err := ShowArticle(root, selector)
		require.NoError(t, err)
		require.Equal(t, "docs/monthly.md", shown.Article.Path)
	}
	const prompt = "---\ntitle: Monthly Title\narticle: docs/monthly.md\n---\nPrompt body\n"
	putContent(t, root, "prompts/monthly.md", prompt)
	_, _, showErr := ShowArticle(root, "onthl")
	title := "Revised"
	_, updateErr := UpdateArticle(root, "onthl", ArticleUpdateOptions{Title: &title})
	require.ErrorContains(t, showErr, "not found")
	require.ErrorContains(t, updateErr, "not found")
	promptAfter, err := os.ReadFile(filepath.Join(root, "prompts/monthly.md"))
	require.NoError(t, err)
	require.Equal(t, prompt, string(promptAfter))
	if _, err := ResolveArticleSelector(root, "month"); err == nil {
		t.Fatal("write selector inherited loose read matching")
	}
	if after, _ := os.ReadFile(filepath.Join(root, "mind-index.yaml")); string(after) != string(before) {
		t.Fatal("read views wrote index")
	}
	if _, _, err := ShowArticle(root, "../outside"); err == nil {
		t.Fatal("outside selector accepted")
	}
}

func TestFrozenArticleBindings(t *testing.T) {
	t.Run("prompt_view_none_when_no_prompt_binds", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}}
		prompts, _ := articleBindings(model.Index{Articles: &articles})
		if prompts["docs/a.md"] != nil {
			t.Fatal("invented prompt")
		}
	})
	t.Run("prompt_view_bound_single_match", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}}
		mode := "research"
		entries := []model.Prompt{{Path: "prompts/a.md", Article: "docs/a.md", Mode: &mode, UpdatedAt: "2026-07-12T00:00:00Z"}}
		prompts, _ := articleBindings(model.Index{Articles: &articles, Prompts: &entries})
		view := prompts["docs/a.md"]
		if view == nil || view.Path != "prompts/a.md" || view.BindingStatus != "bound" || len(view.Conflicts) != 0 {
			t.Fatalf("%#v", view)
		}
	})
	t.Run("prompt_view_duplicate_lists_all_conflicts", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}}
		entries := []model.Prompt{{Path: "prompts/b.md", Article: "docs/a.md"}, {Path: "prompts/a.md", Article: "docs/a.md"}}
		prompts, _ := articleBindings(model.Index{Articles: &articles, Prompts: &entries})
		view := prompts["docs/a.md"]
		if view == nil || view.BindingStatus != "duplicate" || strings.Join(view.Conflicts, ",") != "prompts/a.md,prompts/b.md" {
			t.Fatalf("%#v", view)
		}
	})
	t.Run("thinking_view_present_and_absent", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}}
		entries := []model.Thinking{{Path: "thinking/a.md", Article: "docs/a.md"}}
		_, thoughts := articleBindings(model.Index{Articles: &articles, Thinking: &entries})
		if articleThinkingView(thoughts, "docs/a.md") == nil || articleThinkingView(thoughts, "docs/missing.md") != nil {
			t.Fatal("thinking lookup mismatch")
		}
	})
	t.Run("thinking_view_declared_target_overrides_file_stem", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/amber-file.md"}, {Path: "docs/no-link.md"}}
		entries := []model.Thinking{
			{Path: "thinking/renamed.md", Article: "docs/amber-file.md"},
			{Path: "thinking/no-link.md", Article: "docs/absent.md"},
			{Path: "thinking/legacy.md"},
		}
		_, thoughts := articleBindings(model.Index{Articles: &articles, Thinking: &entries})
		if got := articleThinkingView(thoughts, "docs/amber-file.md"); got == nil || got.Path != "thinking/renamed.md" {
			t.Fatalf("explicit target not found: %#v", got)
		}
		if got := articleThinkingView(thoughts, "docs/no-link.md"); got != nil {
			t.Fatalf("dangling target rebound by filename: %#v", got)
		}
		if got := articleThinkingView(thoughts, "docs/legacy.md"); got == nil || got.Path != "thinking/legacy.md" {
			t.Fatalf("legacy filename fallback lost: %#v", got)
		}
	})
	t.Run("batch_prompt_views_match_per_article_lookup", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}, {Path: "docs/b.md"}}
		mode := "research"
		entries := []model.Prompt{{Path: "prompts/a.md", Article: "docs/a.md", Mode: &mode}, {Path: "prompts/b.md", Article: "docs/b.md"}, {Path: "prompts/b-dup.md", Article: "docs/b.md"}}
		prompts, _ := articleBindings(model.Index{Articles: &articles, Prompts: &entries})
		if len(prompts) != 2 || prompts["docs/a.md"].BindingStatus != "bound" || prompts["docs/a.md"].Path != "prompts/a.md" || prompts["docs/b.md"].BindingStatus != "duplicate" || strings.Join(prompts["docs/b.md"].Conflicts, ",") != "prompts/b-dup.md,prompts/b.md" {
			t.Fatalf("%#v", prompts)
		}
	})
	t.Run("batch_thinking_views_match_per_article_lookup", func(t *testing.T) {
		articles := []model.Article{{Path: "docs/a.md"}}
		entries := []model.Thinking{{Path: "thinking/a.md", Article: "docs/a.md"}}
		_, thoughts := articleBindings(model.Index{Articles: &articles, Thinking: &entries})
		if len(thoughts) != 1 || articleThinkingView(thoughts, "docs/a.md").Path != "thinking/a.md" {
			t.Fatalf("%#v", thoughts)
		}
	})
}

func TestArticleReadViewsHonorThinkingTargetsAndLegacyFallback(t *testing.T) {
	root := canonicalPath(t.TempDir())
	putContent(t, root, "mind.yaml", "schema: '1'\n")
	putContent(t, root, "mind-index.yaml", "schema: '1'\narticles:\n  docs/amber-file: {title: Amber, article_path: docs/amber-file.md}\n  docs/no-link: {title: No link, article_path: docs/no-link.md}\n  docs/legacy: {title: Legacy, article_path: docs/legacy.md}\nthinking:\n  renamed: {path: thinking/renamed.md, article: docs/amber-file.md}\n  dangling: {path: thinking/no-link.md, article: docs/absent.md}\n  legacy: {path: thinking/legacy.md, article: ''}\n  unmatched: {path: thinking/unmatched.md, article: ''}\n")
	putContent(t, root, "docs/amber-file.md", "amber")
	putContent(t, root, "docs/no-link.md", "no link")
	putContent(t, root, "docs/legacy.md", "legacy")
	for _, test := range []struct {
		article, thinking string
	}{
		{"docs/amber-file.md", "thinking/renamed.md"},
		{"docs/no-link.md", ""},
		{"docs/legacy.md", "thinking/legacy.md"},
	} {
		shown, _, err := ShowArticle(root, test.article)
		require.NoError(t, err)
		if test.thinking == "" {
			require.Nil(t, shown.Thinking)
		} else {
			require.NotNil(t, shown.Thinking)
			require.Equal(t, test.thinking, shown.Thinking.Path)
		}
	}
	items, _, err := ListArticleItems(root)
	require.NoError(t, err)
	byPath := make(map[string]ArticleListItem, len(items))
	for _, item := range items {
		byPath[item.Article.Path] = item
	}
	require.Equal(t, "thinking/renamed.md", byPath["docs/amber-file.md"].Thinking.Path)
	require.Nil(t, byPath["docs/no-link.md"].Thinking)
	require.Equal(t, "thinking/legacy.md", byPath["docs/legacy.md"].Thinking.Path)
}
