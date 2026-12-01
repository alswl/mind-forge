package content

import (
	"path/filepath"
	"sort"
	"time"

	"github.com/alswl/mind-forge/pkg/common/model"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

// PreviewRefreshedArticle derives the article cache without publishing any index
// or role projection. It uses the same checked article plan as indexing.
func PreviewRefreshedArticle(project, selector string, config *model.MindConfig) (model.Article, error) {
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return model.Article{}, err
	}
	index, err := store.ReadIndex(filepath.Join(project, "mind-index.yaml"), true)
	if err != nil {
		return model.Article{}, err
	}
	scanned, err := ScanArticleDocs(project, config)
	if err != nil {
		return model.Article{}, err
	}
	plan, _, err := planArticleIndex(project, config, index.Value, scanned, layout.Articles, time.Time{})
	if err != nil {
		return model.Article{}, err
	}
	sort.SliceStable(plan.articles, func(i, j int) bool { return plan.articles[i].Path < plan.articles[j].Path })
	return ResolveIndexedEntries(plan.articles, selector)
}
