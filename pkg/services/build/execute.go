package build

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/task"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type Artifact struct {
	Size         int64
	Revision     string
	Digest       string
	ImageRenders []ImageResult
}

func (p *Prepared) Execute(repo string, runner PipelineRunner) (int64, []string, error) {
	artifact, warnings, err := p.ExecuteArtifact(repo, runner)
	return artifact.Size, warnings, err
}

func (p *Prepared) ExecuteArtifact(repo string, runner PipelineRunner) (Artifact, []string, error) {
	ctx := task.Context(p.Context)
	if err := ctx.Err(); err != nil {
		return Artifact{}, nil, err
	}
	if p.Plan.DryRun {
		return Artifact{}, nil, output.Usage("cannot publish a dry-run build plan", "")
	}
	var dirs map[string]string
	if len(p.imageLocks) != 0 {
		locked, unlock, err := p.lockImages(ctx)
		if err != nil {
			return Artifact{}, nil, err
		}
		defer unlock()
		fresh, err := p.refreshImages()
		if err != nil {
			return Artifact{}, nil, err
		}
		if !maps.Equal(p.imageLocks, fresh.imageLocks) {
			return Artifact{}, nil, output.Usage("article image targets changed while acquiring locks", "retry the build")
		}
		dirs, p = locked, fresh
	}
	if err := p.validateOutput(); err != nil {
		return Artifact{}, nil, err
	}
	body, revision, warnings, err := p.RenderWithRevision()
	if err != nil {
		return Artifact{}, warnings, err
	}
	imageResults, err := p.executeImageJobs(ctx, dirs)
	if err != nil {
		return Artifact{}, warnings, err
	}
	task.Notify(p.Context, task.Stage{Operation: "build", Name: "writing output"})
	if err := task.Context(p.Context).Err(); err != nil {
		return Artifact{}, warnings, err
	}
	inventory := pipelineInventory{excluded: p.imageStateExclusion()}
	if p.refreshImages != nil {
		fresh, err := p.refreshExecutionImages()
		if err != nil {
			return Artifact{}, warnings, err
		}
		inventory.approved = fresh.legacyProducers
	}
	if err := p.validateOutput(); err != nil {
		return Artifact{}, warnings, err
	}
	if err := os.MkdirAll(filepath.Dir(p.Plan.OutputPath), 0755); err != nil {
		return Artifact{}, warnings, err
	}
	if err := (store.AtomicWriter{}).Write(p.Plan.OutputPath, []byte(body), 0644); err != nil {
		return Artifact{}, warnings, err
	}
	if runner == nil {
		runner = NewPipelineRunner(task.Context(p.Context), p.processIO)
	}
	_, notes, err := runPipelineContext(ctx, p.project, p.assets, p.config.Pipeline, false, runner, inventory)
	warnings = append(warnings, notes...)
	if err != nil {
		return Artifact{}, warnings, err
	}
	if p.Location != nil {
		if err := content.IndexOutputProjection(repo, p.project); err != nil {
			return Artifact{}, warnings, err
		}
	} else if len(p.imageJobs) == 0 {
		if err := p.autoIndex(time.Now()); err != nil {
			warnings = append(warnings, "auto-index failed: "+err.Error())
		}
	}
	return Artifact{Size: int64(len(body)), Revision: revision, Digest: markdown.Digest(body), ImageRenders: imageResults}, warnings, nil
}

func (p *Prepared) autoIndex(now time.Time) error {
	path := filepath.Join(p.project, "mind-index.yaml")
	index, err := store.ReadIndex(path, true)
	if err != nil {
		return err
	}
	source := p.Plan.ArticlePath
	if info, err := os.Stat(source); err == nil && info.IsDir() {
		candidate := filepath.Join(source, p.Plan.Article+".md")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			source = candidate
		}
	}
	rel, err := filepath.Rel(p.project, source)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	articles := []model.Article{}
	if index.Value.Articles != nil {
		articles = append(articles, (*index.Value.Articles)...)
	}
	for _, article := range articles {
		if article.Path == rel {
			return nil
		}
	}
	timestamp := now.UTC().Format(time.RFC3339)
	articles = append(articles, model.Article{Title: strings.ReplaceAll(p.Plan.Article, "-", " "), Project: filepath.Base(p.project), Type: "blog", Path: rel, Status: "published", CreatedAt: timestamp, UpdatedAt: timestamp})
	updated := index.Value
	updated.Articles = &articles
	return index.Write(path, updated, false)
}
