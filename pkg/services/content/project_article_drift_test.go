package content

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/stretchr/testify/require"
)

func TestProjectArticleDriftChecksRegisteredIdentityAndBindings(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\ncontent_layout: category\nlayout: {articles: drafts}\n")
	index := "schema: '1'\n# keep this header\narticles:\n  drafts/live: {title: Live, article_path: drafts/live/}\n  drafts/retired: {title: Retired, article_path: 'drafts/retired note.md'}\nprompts:\n  live: {path: prompts/live.md, article: drafts/live/}\n  lost: {path: prompts/lost.md, article: drafts/live/}\nthinking:\n  live: {path: thinking/live.md, article: drafts/live/}\n"
	putContent(t, project, "mind-index.yaml", index)
	putContent(t, project, "drafts/live/intro.md", "---\ntitle: ignored\n---\n[valid](tail.md) and [ordinary](../unknown.md)\n\n[retired][old]\n\n[old]: ../retired%20note.md#section\n\n```reference\n[ignored](../retired%20note.md)\n```\n")
	putContent(t, project, "drafts/live/tail.md", "Tail\n")
	putContent(t, project, "drafts/new.md", "New\n")
	putContent(t, project, "prompts/live.md", "---\narticle: drafts/unknown.md\n---\n")
	putContent(t, project, "thinking/live.md", "---\narticle: live\n---\n")

	issues, err := lintArticleDrift(t.Context(), project, project)
	require.NoError(t, err)
	require.Len(t, issues, 6)
	require.Equal(t, model.ProjectLintIssue{
		Severity: "error", Kind: "broken_article_link", Path: "drafts/retired note.md", Origin: "drafts/live/intro.md", Line: 6,
		Message: `link points to missing registered article "drafts/retired note.md"`,
	}, issues[0])
	for i, kind := range []string{"invalid_prompt_target", "missing_article", "missing_prompt", "prompt_binding_mismatch", "unregistered_article"} {
		require.Equal(t, kind, issues[i+1].Kind)
	}
	raw, err := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
	require.NoError(t, err)
	require.Equal(t, index, string(raw))
}

func TestProjectArticleDriftEmptyProject(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\ncontent_layout: bundle\n")
	issues, err := lintArticleDrift(t.Context(), project, project)
	require.NoError(t, err)
	require.Empty(t, issues)
	_, err = os.Stat(filepath.Join(project, "mind-index.yaml"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestProjectArticleDriftChecksBundleRoles(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\ncontent_layout: bundle\n")
	putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n  note/final: {title: Final, article_path: note/final.md}\nprompts:\n  note: {path: note/prompt.md, article: note/final.md}\nthinking:\n  note: {path: note/thinking.md, article: note/final.md}\n")
	putContent(t, project, "note/final.md", "[valid](prompt.md)\n")
	putContent(t, project, "note/prompt.md", "---\narticle: note/final.md\n---\n")
	putContent(t, project, "note/thinking.md", "Ledger\n")

	issues, err := lintArticleDrift(t.Context(), project, project)
	require.NoError(t, err)
	require.Empty(t, issues)

	putContent(t, project, "note/thinking.md", "---\narticle: note/missing.md\n---\n")
	issues, err = lintArticleDrift(t.Context(), project, project)
	require.NoError(t, err)
	require.Len(t, issues, 2)
	require.Equal(t, "invalid_thinking_target", issues[0].Kind)
	require.Equal(t, "thinking_binding_mismatch", issues[1].Kind)
	require.Equal(t, 2, issues[1].Line)
}

func TestArticleDriftLinksReadMarkdownLocations(t *testing.T) {
	body := "---\ntitle: '[ignored](old.md)'\n---\n`[code](old.md)` ![image](old.md) [remote](https://other/old.md)\n\n" +
		"| Header |\n| --- |\n| [](./old.md?x=1#section) |\n\n> [ref][id]\n\n[id]: old.md\n"
	require.Equal(t, []articleDriftLink{{"docs/old.md", 8}, {"docs/old.md", 10}}, articleDriftLinks(body, "docs/live.md"))
}

func TestProjectArticleDriftRequiresPromptTargets(t *testing.T) {
	for _, tc := range []struct {
		name, indexTarget, body, origin string
		line, count                     int
	}{
		{"empty on both sides", ", article: ''", "---\narticle: ''\n---\n", "mind-index.yaml", 0, 1},
		{"omitted on both sides", "", "Prompt\n", "mind-index.yaml", 0, 1},
		{"missing in index only", "", "---\narticle: docs/live.md\n---\n", "mind-index.yaml", 0, 2},
		{"empty in file only", ", article: docs/live.md", "---\narticle: ''\n---\n", "prompts/live.md", 2, 2},
		{"omitted in file only", ", article: docs/live.md", "Prompt\n", "prompts/live.md", 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			putContent(t, project, "mind.yaml", "schema: '1'\n")
			putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n  docs/live: {title: Live, article_path: docs/live.md}\nprompts:\n  live: {path: prompts/live.md"+tc.indexTarget+"}\nthinking:\n  standalone: {path: thinking/standalone.md, article: ''}\n")
			putContent(t, project, "docs/live.md", "Live\n")
			putContent(t, project, "prompts/live.md", tc.body)
			putContent(t, project, "thinking/standalone.md", "Ledger\n")

			issues, err := lintArticleDrift(t.Context(), project, project)
			require.NoError(t, err)
			require.Len(t, issues, tc.count)
			require.Equal(t, model.ProjectLintIssue{
				Severity: "error", Kind: "invalid_prompt_target", Path: "prompts/live.md",
				Origin: tc.origin, Line: tc.line, Message: "prompt has no article binding target",
			}, issues[0])
			if tc.count == 2 {
				require.Equal(t, "prompt_binding_mismatch", issues[1].Kind)
			}
		})
	}
}

func TestProjectArticleDriftKeepsExplicitThinkingTargetWhenStemDoesNotResolve(t *testing.T) {
	project := t.TempDir()
	putContent(t, project, "mind.yaml", "schema: '1'\n")
	putContent(t, project, "mind-index.yaml", "schema: '1'\narticles:\n  docs/live: {title: Live, article_path: docs/live.md}\nthinking:\n  standalone: {path: thinking/standalone.md}\n")
	putContent(t, project, "docs/live.md", "Live\n")
	putContent(t, project, "thinking/standalone.md", "---\narticle: standalone\n---\nLedger\n")

	issues, err := lintArticleDrift(t.Context(), project, project)
	require.NoError(t, err)
	require.Len(t, issues, 2)
	require.Equal(t, "invalid_thinking_target", issues[0].Kind)
	require.Equal(t, "thinking/standalone.md", issues[0].Origin)
	require.Equal(t, 2, issues[0].Line)
	require.Equal(t, "thinking_binding_mismatch", issues[1].Kind)
}

func TestProjectArticleDriftChecksRoleFilesWithAndWithoutProjection(t *testing.T) {
	for _, layout := range []string{"legacy", "category", "bundle"} {
		t.Run(layout, func(t *testing.T) {
			project := t.TempDir()
			config := "schema: '1'\nlayout: {templates: blueprints}\n"
			if layout != "legacy" {
				config += "content_layout: " + layout + "\n"
			}
			putContent(t, project, "mind.yaml", config)
			putContent(t, project, "docs/live.md", "Live\n")
			putContent(t, project, "blueprints/thinking.md", "---\narticle: missing.md\n---\n")
			putContent(t, project, ".hidden/thinking.md", "---\narticle: missing.md\n---\n")
			putContent(t, project, "notes/readme.md", "---\narticle: missing.md\n---\n")
			putContent(t, project, "prompts/.hidden.md", "---\narticle: missing.md\n---\n")
			putContent(t, project, "prompts/templates/sample.md", "---\narticle: missing.md\n---\n")
			thinking, prompt, independent := "thinking/ledger.md", "prompts/live.md", "thinking/independent.md"
			if layout == "bundle" {
				thinking, prompt, independent = "ledger/thinking.md", "live/prompt.md", "independent/thinking.md"
			}
			putContent(t, project, thinking, "---\narticle: ledger\n---\nLedger\n")
			putContent(t, project, prompt, "---\narticle: 'docs/live.md' # explicit target\n---\nPrompt\n")
			putContent(t, project, independent, "---\narticle: # no target yet\n---\nStandalone ledger\n")
			baseIndex := "schema: '1'\narticles:\n  docs/live: {title: Live, article_path: docs/live.md}\n"
			putContent(t, project, "mind-index.yaml", baseIndex+
				"prompts:\n  live: {path: "+prompt+", article: docs/live.md}\n"+
				"thinking:\n  ledger: {path: "+thinking+"}\n")
			issues, err := lintArticleDrift(t.Context(), project, project)
			require.NoError(t, err)
			require.Len(t, issues, 2)
			require.Equal(t, "invalid_thinking_target", issues[0].Kind)
			require.Equal(t, thinking, issues[0].Origin)
			require.Equal(t, 2, issues[0].Line)

			putContent(t, project, "mind-index.yaml", baseIndex)
			issues, err = lintArticleDrift(t.Context(), project, project)
			require.NoError(t, err)
			require.Len(t, issues, 3)
			require.Equal(t, "invalid_thinking_target", issues[0].Kind)
			require.Equal(t, thinking, issues[0].Origin)
			require.Equal(t, 2, issues[0].Line)
			require.Equal(t, "unregistered_prompt_binding", issues[1].Kind)
			require.Equal(t, prompt, issues[1].Origin)
			require.Equal(t, 2, issues[1].Line)
			require.Equal(t, "unregistered_thinking_binding", issues[2].Kind)

			putContent(t, project, prompt, "---\narticle: docs/missing.md\n---\nPrompt\n")
			putContent(t, project, thinking, "Standalone ledger\n")
			issues, err = lintArticleDrift(t.Context(), project, project)
			require.NoError(t, err)
			require.Len(t, issues, 2)
			require.Equal(t, "invalid_prompt_target", issues[0].Kind)
			require.Equal(t, prompt, issues[0].Origin)
			require.Equal(t, 2, issues[0].Line)
			require.Equal(t, "unregistered_prompt_binding", issues[1].Kind)

			putContent(t, project, prompt, "---\narticle: docs/missing.md\nNo closing front matter\n")
			putContent(t, project, thinking, "Standalone ledger\n")
			issues, err = lintArticleDrift(t.Context(), project, project)
			require.NoError(t, err)
			require.Empty(t, issues)
		})
	}
}
