package publish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/task"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type RunOptions struct {
	Context                                          context.Context
	Target, Revision, ExpectedPayload                *string
	FromConfirmation                                 bool
	IncludeImageSources                              bool
	approve                                          bool
	DryRun, Force, StripFrontMatter, KeepFrontMatter bool
}
type UpdateOptions struct {
	Target                string
	Status, URL, FromPath *string
	DryRun                bool
	Now                   time.Time
}

func articleFor(root, project, selector string, config *model.MindConfig) (model.Article, *model.Output, error) {
	if config.ContentLayout != nil {
		selected, err := content.ResolveOutput(root, project, selector)
		if err != nil {
			return model.Article{}, nil, err
		}
		return model.Article{Title: selected.Name, Project: filepath.Base(project), Path: selected.Path, Type: "blog", Status: "draft"}, &selected, nil
	}
	article, err := content.ResolveIndexedArticle(project, selector)
	return article, nil, err
}

func LocateArtifact(project string, config *model.MindConfig, article model.Article, selected *model.Output) (string, uint64, error) {
	var path string
	var err error
	if selected != nil {
		path, err = content.CheckedPath(project, selected.BuildPath)
		if err != nil {
			return "", 0, err
		}
	} else if article.TemplateOrigin != nil {
		path = joined(project, article.Path)
	} else {
		layout, err := app.ResolveAndValidateLayout(project, config)
		if err != nil {
			return "", 0, err
		}
		format := config.Build.Format
		if format == "" {
			format = "md"
		}
		path = joined(joined(project, layout.BuildOutput), content.ArticleOutputStem(article.Path)+"."+format)
	}
	info, err := os.Stat(path)
	if err != nil {
		if selected != nil {
			return "", 0, problem("build_artifact_missing", "build artifact not found: "+path, "build the selected output first")
		}
		if article.TemplateOrigin != nil {
			return "", 0, problem("build_artifact_missing", "build artifact (template source) missing at "+path, "the template-matched file was removed; regenerate it or remove the entry from mind-index.yaml")
		}
		if _, err := os.Stat(joined(project, article.Path)); os.IsNotExist(err) {
			return "", 0, problem("no_article_files", "no article files for '"+article.Title+"'", "create the article file or remove the declaration from mind.yaml")
		}
		return "", 0, problem("build_artifact_missing", "build artifact not found: "+path, "run `mf build "+content.ArticleOutputStem(article.Path)+"` first")
	}
	return path, uint64(info.Size()), nil
}

func promptDestination(project string, config *model.MindConfig, target model.PublishTarget, article model.Article, selected *model.Output) (string, error) {
	override := configString(target, "out_path")
	if selected != nil {
		if override == "" {
			override = "build/" + selected.Mind + "/" + selected.Name + ".yuque.md"
		}
		if !strings.HasPrefix(override, "build/") {
			return "", output.Usage("publish artifact must stay under project build/", "")
		}
		return content.CheckedPath(project, override)
	}
	if strings.TrimSpace(override) != "" {
		path, err := store.CanonicalWithin(project, joined(project, override))
		if err != nil {
			return "", output.Usage("out_path '"+override+"' resolves outside the project", "use a project-relative path")
		}
		return path, nil
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return "", err
	}
	format := config.Build.Format
	if format == "" {
		format = "md"
	}
	return joined(joined(project, layout.BuildOutput), content.ArticleOutputStem(article.Path)+".yuque."+format), nil
}

func publishFile(path, body string, force bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if _, err := os.Stat(path); err == nil && !force {
		return problem("file_exists", "file already exists: "+path, "use --force to overwrite")
	}
	return (store.AtomicWriter{}).Write(path, []byte(body), 0644)
}

func Run(root, project, selector string, opts RunOptions) (model.PublishRunOutcome, *model.Output, []string, error) {
	var result model.PublishRunOutcome
	ctx := task.Context(opts.Context)
	task.Notify(ctx, task.Stage{Operation: "publish", Name: "preparing publication"})
	if err := ctx.Err(); err != nil {
		return result, nil, nil, err
	}
	if selector == "" || strings.Contains(selector, "\\") {
		return result, nil, nil, output.Usage("invalid article name: '"+selector+"'", "article must be kebab-case or template-name/slot-value")
	}
	config, err := content.ConfigFor(project)
	if err != nil {
		return result, nil, nil, err
	}
	format := config.Build.Format
	if format == "" {
		format = "md"
	}
	if opts.IncludeImageSources {
		if opts.Target == nil || *opts.Target == "" {
			return result, nil, nil, output.Usage("--include-image-sources requires an explicit --target", "")
		}
		if config.ContentLayout != nil && *config.ContentLayout != "category" || config.ContentLayout == nil && format != "md" && format != "markdown" {
			return result, nil, nil, imageSourcesUnsupported()
		}
		if config.ContentLayout == nil && !opts.DryRun && (opts.ExpectedPayload == nil || *opts.ExpectedPayload == "") {
			return result, nil, nil, output.Usage("Legacy publication with --include-image-sources requires --payload-sha256", "preview the exact local payload first")
		}
		if config.ContentLayout != nil && !opts.DryRun && (opts.Revision == nil || *opts.Revision == "") {
			return result, nil, nil, output.Usage("Output publication with --include-image-sources requires --revision", "preview the current Output and approve its exact local payload")
		}
	}
	article, selected, err := articleFor(root, project, selector, config)
	if err != nil && config.ContentLayout == nil && opts.Revision == nil && !opts.IncludeImageSources {
		if opts.DryRun {
			article, err = content.PreviewRefreshedArticle(project, selector, config)
		} else {
			if _, _, refreshErr := content.IndexArticles(project, false, time.Now()); refreshErr != nil {
				return result, nil, nil, refreshErr
			}
			article, selected, err = articleFor(root, project, selector, config)
		}

		if err != nil {
			var failure *output.Error
			if errors.As(err, &failure) && failure.Kind == "content_conflict" {
				return result, nil, nil, err
			}
			err = problem("not_found", "article '"+selector+"' not found in mind-index.yaml", "run `mf article index` to refresh the index")
		}
	}
	if err != nil {
		return result, nil, nil, err
	}
	if opts.Revision != nil && selected == nil {
		return result, nil, nil, output.Usage("--revision requires a Mind Output", "")
	}
	resolved, err := ResolveTarget(root, project, config, opts.Target)
	if err != nil {
		return result, selected, nil, err
	}
	target := resolved.Target
	if opts.IncludeImageSources && (target.Type != "local" || article.TemplateOrigin != nil) {
		return result, selected, nil, imageSourcesUnsupported()
	}
	if target.Type != "local" && target.Type != "yuque-prompt" {
		return result, selected, nil, output.NotImplemented("publish target type '"+target.Type+"' is not yet implemented", "tracked in upcoming ROADMAP-004; use type 'local' or 'yuque-prompt' instead")
	}
	if selected != nil && target.Type == "local" && !opts.DryRun {
		if opts.Target == nil || opts.Revision == nil || *opts.Target == "" || *opts.Revision == "" {
			return result, selected, nil, problem("approval_required", "local Output publication requires an explicit target and revision", "read the current revision and record author approval with mf publish ready")
		}
		if selector != selected.Identity {
			return result, selected, nil, output.Usage("guarded publication requires the exact Output identity", "use the identity returned by mf output show")
		}
	}
	if opts.Revision != nil && target.Type != "local" {
		return result, selected, nil, problem("unsupported_publication_target", "target "+target.Name+" cannot record verified publication", "yuque-prompt only generates a prompt")
	}
	if !opts.IncludeImageSources && opts.ExpectedPayload != nil && (selected == nil || target.Type != "local") {
		return result, selected, nil, output.Usage("--payload-sha256 requires local Output publication or --include-image-sources", "")
	}
	artifact, size, err := LocateArtifact(project, config, article, selected)
	if err != nil {
		if opts.IncludeImageSources && selected != nil {
			var failure *output.Error
			if errors.As(err, &failure) && failure.Kind == "build_artifact_missing" {
				html := strings.TrimSuffix(selected.BuildPath, ".md") + ".html"
				if file, pathErr := content.CheckedPath(project, html); pathErr == nil {
					if info, statErr := os.Lstat(file); statErr == nil && info.Mode().IsRegular() {
						return result, selected, nil, imageSourcesUnsupported()
					}
				}
			}
		}
		return result, selected, nil, err
	}
	notes := []string{}
	if target.Type == "local" {
		dir, date, err := LocalPath(resolved.Base, target, article)
		if err != nil {
			return result, selected, nil, err
		}
		prefix := ""
		if target.Prefix != nil {
			prefix = *target.Prefix
		}
		stem := strings.TrimSuffix(selector[strings.LastIndex(selector, "/")+1:], ".md")
		dest := joined(dir, prefix+stem+"."+format)
		if selected != nil {
			dest = joined(joined(dir, selected.Mind), prefix+selected.Name+".md")
			canonical, err := store.CanonicalWithin(string(filepath.Separator), dest)
			if err != nil {
				return result, selected, nil, err
			}
			projectRoot, err := filepath.EvalSymlinks(project)
			if err != nil {
				return result, selected, nil, err
			}
			dest = canonical
			rel, err := filepath.Rel(projectRoot, canonical)
			if err != nil {
				return result, selected, nil, err
			}
			if rel != ".." && !strings.HasPrefix(rel, "../") {
				if !strings.HasPrefix(filepath.ToSlash(rel), "build/") {
					return result, selected, nil, output.Usage("local publish destination inside a mind project must be under build/", "")
				}
				if _, err := content.CheckedPath(project, filepath.ToSlash(rel)); err != nil {
					return result, selected, nil, err
				}
			}
		}
		if opts.IncludeImageSources && store.PathsAlias(artifact, dest) {
			return result, selected, notes, output.Usage("local publication destination overlaps the build artifact", "choose a separate publication destination")
		}
		if size == 0 {
			notes = append(notes, "build artifact is empty")
		}
		task.Notify(ctx, task.Stage{Operation: "publish", Name: "preparing local output"})
		if err := ctx.Err(); err != nil {
			return result, selected, notes, err
		}
		result.Local = &model.LocalRunOutcome{TargetName: target.Name, Article: selector, Source: artifact, Destination: dest, SizeBytes: size, DryRun: opts.DryRun, EffectiveDate: date}
		if selected != nil {
			result.Local.Result = "preview"
		}
		if selected != nil && (opts.Revision != nil || opts.DryRun) {
			if err := guardedLocal(ctx, root, project, config, article, *selected, opts, result.Local, &notes); err != nil {
				return model.PublishRunOutcome{}, selected, notes, err
			}
			return result, selected, notes, nil
		}
		if !opts.DryRun || opts.IncludeImageSources {
			raw, err := readText(artifact)
			if err != nil {
				return result, selected, notes, err
			}
			payload, _, err := prepareLocalPayload(ctx, raw, project, config, article, nil, opts, result.Local)
			if err != nil {
				return result, selected, notes, err
			}
			if opts.DryRun {
				result.Local.Result = "preview"
				return result, selected, notes, nil
			}
			if err := ctx.Err(); err != nil {
				return result, selected, notes, err
			}
			if err := publishFile(dest, payload, opts.Force); err != nil {
				return result, selected, notes, err
			}
		}
		return result, selected, notes, nil
	}
	raw, err := readText(artifact)
	if err != nil {
		return result, selected, nil, err
	}
	if err := ctx.Err(); err != nil {
		return result, selected, nil, err
	}
	task.Notify(ctx, task.Stage{Operation: "publish", Name: "preparing publish prompt"})
	raw = PrepareContent(raw, config, article, opts.StripFrontMatter, opts.KeepFrontMatter)
	transformed, transforms, err := Transforms(raw, filepath.Dir(artifact), target, project)
	if err != nil {
		return result, selected, nil, err
	}
	dest, err := promptDestination(project, config, target, article, selected)
	if err != nil {
		return result, selected, nil, err
	}
	suggested := ""
	prompt := fmt.Sprintf("Prepare this article for the Yuque target %s.\nArticle: %s\nSource: %s", target.Name, selector, article.Path)
	if selected == nil {
		suggested = fmt.Sprintf("mf publish update %s --target %s --status published --target-url <URL>", selector, target.Name)
		prompt = fmt.Sprintf("Please publish the following article to yuque-prompt (target: %s).\nArticle: %s\nSource: %s\nAfter publishing, run:\n\n    %s", target.Name, selector, article.Path, suggested)
	}
	envelope := target.Config
	if envelope == nil {
		envelope = map[string]any{}
	}
	outcome := &model.YuquePromptRunOutcome{TargetName: target.Name, Article: selector, ArticlePath: article.Path, BuildArtifactPath: artifact, Content: transformed, Prompt: prompt, Envelope: envelope, SuggestedUpdateCommand: suggested, DryRun: opts.DryRun, Transforms: transforms}
	if raw == "" {
		notes = append(notes, "build artifact is empty")
	}
	for _, missing := range transforms.SVGPNGMissing {
		notes = append(notes, "no .png counterpart found for '"+missing+"'; kept original .svg reference")
	}
	if err := ctx.Err(); err != nil {
		return result, selected, notes, err
	}
	if !opts.DryRun {
		if err := publishFile(dest, transformed, opts.Force); err != nil {
			return result, selected, notes, err
		}
		outcome.Destination = &dest
	}
	if selected != nil {
		outcome.Result = "prompt_generated"
		if opts.DryRun {
			outcome.Result = "preview"
		}
	}
	result.YuquePrompt = outcome
	return result, selected, notes, nil
}

func Update(root, project, selector string, opts UpdateOptions) (model.PublishUpdateOutcome, *model.Output, error) {
	result := model.PublishUpdateOutcome{Article: selector, TargetName: opts.Target, DryRun: opts.DryRun}
	if selector == "" || strings.Contains(selector, "\\") {
		return result, nil, output.Usage("invalid article name: '"+selector+"'", "provide an article slug or indexed article path")
	}
	if opts.FromPath == nil && opts.Status == nil && opts.URL == nil {
		return result, nil, output.Usage("--status and --target-url cannot both be omitted", "provide at least one of --status or --target-url")
	}
	if opts.FromPath != nil && (opts.Status != nil || opts.URL != nil) {
		return result, nil, output.Usage("--from-path cannot be combined with status or URL changes", "rebind the publish record first, then update its metadata separately")
	}
	config, err := content.ConfigFor(project)
	if err != nil {
		return result, nil, err
	}
	path := filepath.Join(project, "mind-index.yaml")
	index, err := store.ReadIndex(path, true)
	if err != nil {
		return result, nil, err
	}
	article, selected, err := articleFor(root, project, selector, config)
	if err != nil {
		return result, nil, err
	}
	found := false
	if config.Publish.Targets != nil {
		for _, target := range *config.Publish.Targets {
			found = found || target.Name == opts.Target
		}
	}
	if !found {
		return result, selected, problem("not_found", "publish target '"+opts.Target+"' not found in mind.yaml", "check `publish.targets[].name` in mind.yaml")
	}
	records := []model.PublishRecord{}
	if index.Value.PublishRecords != nil {
		records = append(records, (*index.Value.PublishRecords)...)
	}
	pos := -1
	if opts.FromPath != nil {
		if selected != nil {
			return result, selected, output.Usage("--from-path is only available for legacy article shape conversions", "")
		}
		pos, err = findOrphanedRecord(index.Value, records, *opts.FromPath, article.Path, opts.Target)
		if err != nil {
			return result, selected, err
		}
		result.Record = records[pos]
		result.Record.Path = article.Path
		result.Action = "rebound"
	} else {
		var existing *model.PublishRecord
		for n := range records {
			if records[n].Path == article.Path && records[n].TargetName == opts.Target {
				pos = n
				existing = &records[n]
				break
			}
		}
		now := opts.Now
		if now.IsZero() {
			now = time.Now()
		}
		result.Record, result.Action, err = Upsert(existing, article.Path, opts.Target, opts.Status, opts.URL, now)
		if err != nil {
			return result, selected, err
		}
	}
	if !opts.DryRun {
		if pos < 0 {
			records = append(records, result.Record)
		} else {
			records[pos] = result.Record
		}
		updated := index.Value
		updated.PublishRecords = &records
		if err := index.Write(path, updated, false); err != nil {
			return result, selected, err
		}
	}
	return result, selected, nil
}

func findOrphanedRecord(index model.Index, records []model.PublishRecord, from, to, target string) (int, error) {
	oldPath, newPath := strings.TrimRight(from, "/"), strings.TrimRight(to, "/")
	if oldPath == "" || (oldPath != newPath+".md" && newPath != oldPath+".md") {
		return -1, output.Usage("--from-path must name the previous shape of the selected article", "use the exact old path from the publish record")
	}
	if index.Articles != nil {
		for _, article := range *index.Articles {
			if strings.TrimRight(article.Path, "/") == oldPath {
				return -1, problem("content_conflict", "old publish path is still an indexed article: "+from, "check both article paths before rebinding the record")
			}
		}
	}
	pos := -1
	var sourceExists, destinationExists bool
	for i, record := range records {
		if record.TargetName != target {
			continue
		}
		switch strings.TrimRight(record.Path, "/") {
		case newPath:
			destinationExists = true
		case oldPath:
			if sourceExists {
				return -1, problem("content_conflict", "multiple publish records match the old path and target", "compare the existing records before rebinding")
			}
			sourceExists = true
			if record.Path == from {
				pos = i
			}
		}
	}
	if pos < 0 {
		return -1, problem("not_found", "no publish record for "+from+" and target "+target, "check the old path and publish target")
	}
	if destinationExists {
		return -1, problem("content_conflict", "the destination article already has a publish record for target "+target, "compare the existing records before rebinding")
	}
	return pos, nil
}
