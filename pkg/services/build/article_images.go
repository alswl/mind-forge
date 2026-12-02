package build

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/common/task"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type ImagePlan = output.ImagePlan
type ImageResult = output.ImageResult
type ImageProvenance = output.ImageProvenance

type imageJob struct {
	plan        ImagePlan
	target      string
	sources     []string
	assets      string
	executable  string
	args        []string
	metadata    map[string]any
	fingerprint string
	record      store.ImageRecord
}

func imageRuleError(owner, id, detail string) error {
	return output.Usage(fmt.Sprintf("article image %q/%q: %s", owner, id, detail), "")
}

func imageAssetPath(project, assets, name string) (string, error) {
	relative, err := filepath.Rel(project, filepath.Join(assets, name))
	if err != nil || !model.ImageRelativePath(filepath.ToSlash(relative)) {
		return "", errors.New("asset path escapes the project")
	}
	if strings.Split(filepath.ToSlash(relative), "/")[0] == store.ImageStateDirectory {
		return "", errors.New("asset path overlaps article image state")
	}
	return content.CheckedPath(project, filepath.ToSlash(relative))
}

func imageArticleOwner(article model.Article) string {
	return "article:" + filepath.ToSlash(filepath.Clean(article.Path))
}

func (p *Prepared) articleNeedsImageOwner(article model.Article) bool {
	_, ok := p.config.ArticleImages[imageArticleOwner(article)]
	return ok
}

func (p *Prepared) imageOwnerAssets(repo, owner, legacyAssets string, layout *string, articles []model.Article) (string, error) {
	kind, identity, _ := strings.Cut(owner, ":")
	switch {
	case kind == "article" && layout == nil && model.ImageRelativePath(identity):
		matches := 0
		for _, article := range articles {
			if filepath.ToSlash(filepath.Clean(article.Path)) == identity {
				matches++
			}
		}
		if matches == 1 {
			return legacyAssets, nil
		}
	case kind == "output" && layout != nil:
		item, err := content.ResolveOutput(repo, p.project, identity)
		if err == nil && item.Identity == identity {
			if *layout == "bundle" {
				return filepath.Join(p.project, item.Mind, "assets"), nil
			}
			return filepath.Join(p.project, "assets", item.Mind), nil
		}
	}
	return "", output.Usage(fmt.Sprintf("article image owner %q must be a unique canonical managed identity", owner), "")
}

func imageBindings(owner string, declaration model.ArticleImageOwner, rule model.ArticleImageRule, banner *model.BannerConfig) (map[string]any, []ImageProvenance, error) {
	selectors := rule.Select
	values := make(map[string]any, len(selectors))
	provenance := make([]ImageProvenance, 0, len(selectors))
	pointerOwner := strings.NewReplacer("~", "~0", "/", "~1").Replace(owner)
	for _, key := range selectors {
		field := ImageProvenance{Selector: key, Type: "string", Path: "mind.yaml", Key: "/build/article_images/" + pointerOwner + "/metadata/" + key}
		switch key {
		case "banner.text":
			field.Key = "/build/banner/text"
			if banner != nil && strings.TrimSpace(banner.Text) != "" {
				values[key] = strings.TrimSpace(banner.Text)
			}
		case "banner.level":
			field.Key, field.Type = "/build/banner/level", "enum"
			if banner != nil && banner.Level != nil {
				values[key] = *banner.Level
			}
		case "copyright":
			if declaration.Metadata.Copyright != nil {
				values[key] = *declaration.Metadata.Copyright
			}
		case "tags":
			field.Type = "string_array"
			if declaration.Metadata.Tags != nil {
				values[key] = *declaration.Metadata.Tags
			}
		case "watermark":
			if declaration.Metadata.Watermark != nil {
				values[key] = *declaration.Metadata.Watermark
			}
		}
		if _, ok := values[key]; !ok {
			return nil, nil, imageRuleError(owner, rule.ID, "missing selected metadata "+key)
		}
		provenance = append(provenance, field)
	}
	return values, provenance, nil
}

func imageExecutable(ctx context.Context, project, spelling string) (string, string, error) {
	local := strings.HasPrefix(spelling, "./")
	path := joined(project, spelling)
	real, err := store.CanonicalWithin(string(filepath.Separator), path)
	if err != nil {
		return "", "", nil
	}
	if local {
		if _, err := store.CanonicalWithin(project, real); err != nil {
			return "", "", errors.New("project-relative renderer escapes the project")
		}
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", "", nil
	}
	digest, err := store.FileSHA256(ctx, real)
	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	if err != nil {
		return "", "", nil
	}
	return real, digest, nil
}

func imageFingerprint(ctx context.Context, job imageJob, executableDigest string) (string, error) {
	inputs := make([]string, 0, len(job.sources))
	for _, path := range job.sources {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return "", imageRuleError(job.plan.Owner, job.plan.ID, "missing or non-regular source "+filepath.Base(path))
		}
		digest, err := store.FileSHA256(ctx, path)
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if err != nil {
			return "", imageRuleError(job.plan.Owner, job.plan.ID, "cannot read source "+filepath.Base(path))
		}
		inputs = append(inputs, digest)
	}
	data, err := json.Marshal([]any{1, job.plan.Owner, job.plan.Target, job.plan.Sources, inputs, job.metadata,
		job.plan.Renderer, job.executable, executableDigest, job.args})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}

func imageDecision(ctx context.Context, job imageJob, exists bool) (string, error) {
	record := job.record
	switch {
	case record.Version == 1 && record.Attempt == "failed":
		return "failed_attempt", nil
	case record.Version == 1 && record.Attempt == "pending":
		return "incomplete_attempt", nil
	case job.executable == "":
		return "renderer_unavailable", nil
	case !exists:
		return "missing_output", nil
	case record.Version != 1:
		return "unverified_output", nil
	case record.Fingerprint != job.fingerprint:
		return "changed_inputs", nil
	}
	digest, err := store.FileSHA256(ctx, job.target)
	if err != nil {
		return "", err
	}
	if digest != record.Digest {
		return "changed_output", nil
	}
	return "matching_success", nil
}

func (p *Prepared) prepareArticleImages(repo, source, legacyAssets string, layout *string, articles []model.Article) error {
	records, err := store.ReadImageRecords(p.project)
	if err != nil {
		return err
	}
	if len(records) == 0 && len(p.config.ArticleImages) == 0 {
		return nil
	}
	if err := p.checkImageStateOverlap(); err != nil {
		return err
	}
	owner := ""
	if p.Location != nil {
		owner = "output:" + p.Location.Identity
	} else {
		var matches []model.Article
		for _, article := range articles {
			if store.PathsAlias(joined(p.project, filepath.Clean(article.Path)), source) {
				matches = append(matches, article)
			}
		}
		for _, article := range matches {
			if p.articleNeedsImageOwner(article) {
				if len(matches) != 1 {
					return output.Usage("ambiguous indexed owner for article images", "")
				}
				owner = imageArticleOwner(article)
			}
		}
		if owner == "" {
			indexed, err := content.ResolveIndexedEntriesWithUniqueOwner(articles, p.Plan.Article, p.articleNeedsImageOwner)
			if errors.Is(err, content.ErrAmbiguousImageOwner) {
				return err
			}
			if err == nil && p.articleNeedsImageOwner(indexed) {
				return output.Usage("article image owner does not match the selected source", "use its canonical indexed path")
			}
		}
	}
	p.imageLocks = map[string]bool{}
	owners := make([]string, 0, len(p.config.ArticleImages))
	for key := range p.config.ArticleImages {
		owners = append(owners, key)
	}
	sort.Strings(owners)
	var jobs []imageJob
	for _, key := range owners {
		assets, err := p.imageOwnerAssets(repo, key, legacyAssets, layout, articles)
		if err != nil {
			return err
		}
		entry := p.config.ArticleImages[key]
		rules := append([]model.ArticleImageRule(nil), entry.Renders...)
		sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
		for _, rule := range rules {
			job, err := p.prepareImageJob(key, assets, entry, rule)
			if err != nil {
				return err
			}
			jobs = append(jobs, job)
		}
	}
	if err := p.checkImageInventory(jobs, records); err != nil {
		return err
	}
	for _, job := range jobs {
		if job.plan.Owner != owner {
			continue
		}
		job, err := p.selectImageJob(job, records)
		if err != nil {
			return err
		}
		p.imageJobs = append(p.imageJobs, job)
		p.Plan.ImageRenders = append(p.Plan.ImageRenders, job.plan)
		p.imageLocks[p.imageLockPath(job.target)] = true
	}
	return nil
}

func (p *Prepared) prepareImageJob(owner, assets string, entry model.ArticleImageOwner, rule model.ArticleImageRule) (imageJob, error) {
	job := imageJob{assets: assets, args: append([]string{}, rule.Renderer.Args...), sources: []string{}}
	job.plan = ImagePlan{Owner: owner, ID: rule.ID, Renderer: rule.Renderer.Executable, Failure: rule.Failure, Sources: []string{}}
	var err error
	job.target, err = imageAssetPath(p.project, assets, rule.Target)
	if err != nil {
		return job, imageRuleError(owner, rule.ID, "invalid target "+rule.Target)
	}
	job.plan.Target = pipelineRelative(p.project, job.target)
	for _, name := range rule.Sources {
		path, err := imageAssetPath(p.project, assets, name)
		if err != nil {
			return job, imageRuleError(owner, rule.ID, "invalid source "+name)
		}
		if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
			return job, imageRuleError(owner, rule.ID, "non-regular source "+name)
		}
		for _, other := range job.sources {
			if store.PathsAlias(path, other) {
				return job, imageRuleError(owner, rule.ID, "duplicate source "+name)
			}
		}
		job.sources = append(job.sources, path)
		job.plan.Sources = append(job.plan.Sources, pipelineRelative(p.project, path))
	}
	job.metadata, job.plan.Provenance, err = imageBindings(owner, entry, rule, p.config.Banner)
	return job, err
}

func (p *Prepared) selectImageJob(job imageJob, records []store.ImageRecord) (imageJob, error) {
	for _, record := range records {
		if store.PathsAlias(job.target, joined(p.project, record.Target)) {
			job.record = record
			break
		}
	}
	ctx := task.Context(p.Context)
	executable, digest, err := imageExecutable(ctx, p.project, job.plan.Renderer)
	if err != nil {
		if ctx.Err() != nil {
			return job, ctx.Err()
		}
		return job, imageRuleError(job.plan.Owner, job.plan.ID, err.Error())
	}
	job.executable = executable
	job.fingerprint, err = imageFingerprint(ctx, job, digest)
	if err != nil {
		return job, err
	}
	info, err := os.Stat(job.target)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return job, err
	}
	job.plan.Reason, err = imageDecision(ctx, job, info != nil)
	job.plan.Action = "render"
	if job.plan.Reason == "matching_success" {
		job.plan.Action = "reuse"
	}
	return job, err
}

func (p *Prepared) imageLockPath(target string) string {
	path := pipelineRelative(p.project, target)
	if store.CaseInsensitivePath(filepath.Dir(target)) {
		path = strings.ToLower(path)
	}
	return path
}

func (p *Prepared) checkImageStateOverlap() error {
	state := filepath.Join(p.project, store.ImageStateDirectory)
	for current := p.Plan.OutputPath; ; current = filepath.Dir(current) {
		if store.PathsAlias(current, state) {
			return output.Usage("article output overlaps article image state", "")
		}
		if current == filepath.Dir(current) {
			return nil
		}
	}
}

func (p *Prepared) checkImageInventory(jobs []imageJob, records []store.ImageRecord) error {
	for i, job := range jobs {
		conflict := func(detail string) error { return imageRuleError(job.plan.Owner, job.plan.ID, detail) }
		if store.FileClaimsOverlap(p.Plan.OutputPath, job.target) {
			return conflict("article output conflicts with target " + job.plan.Target)
		}
		for _, source := range job.sources {
			if store.FileClaimsOverlap(p.Plan.OutputPath, source) {
				return conflict("article output conflicts with source " + pipelineRelative(p.project, source))
			}
		}
		for j, other := range jobs {
			if i < j && store.FileClaimsOverlap(job.target, other.target) {
				return conflict("another producer claims target " + job.plan.Target)
			}
			for _, source := range other.sources {
				if store.FileClaimsOverlap(job.target, source) {
					return conflict("target conflicts with a declared source " + job.plan.Target)
				}
			}
		}
		claimed := false
		for _, record := range records {
			if !store.FileClaimsOverlap(job.target, joined(p.project, record.Target)) {
				continue
			}
			if claimed || job.plan.Owner != record.Owner || job.plan.ID != record.Rule ||
				p.imageLockPath(job.target) != p.imageLockPath(joined(p.project, record.Target)) {
				return conflict("another producer owns target " + job.plan.Target)
			}
			claimed = true
		}
		info, err := os.Lstat(job.target)
		switch {
		case err == nil && (!claimed || !info.Mode().IsRegular()):
			return conflict("target already exists and is not a regular owned image " + job.plan.Target)
		case err != nil && !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	for _, record := range records {
		target, err := imageAssetPath(p.project, p.project, record.Target)
		if err != nil || filepath.Ext(target) != ".png" {
			return output.Usage("invalid article image ownership target", "")
		}
		if store.FileClaimsOverlap(p.Plan.OutputPath, target) {
			return imageRuleError(record.Owner, record.Rule, "article output conflicts with owned target "+record.Target)
		}
	}
	return p.checkImageLegacyPipeline(jobs, records)
}

func (p *Prepared) checkImageLegacyPipeline(jobs []imageJob, records []store.ImageRecord) error {
	if len(p.config.Pipeline) == 0 {
		return nil
	}
	ctx := task.Context(p.Context)
	roots := map[string]bool{p.assets: true}
	for _, job := range jobs {
		roots[job.assets] = true
	}
	rootPaths := make([]string, 0, len(roots))
	for root := range roots {
		rootPaths = append(rootPaths, root)
	}
	sort.Strings(rootPaths)
	for _, root := range rootPaths {
		stages, _, err := runPipelineContext(ctx, p.project, root, p.config.Pipeline, true, nil, pipelineInventory{
			excluded: p.imageStateExclusion(), plannedInput: p.Plan.OutputPath,
		})
		if err != nil {
			return err
		}
		if root == p.assets {
			p.legacyProducers = make(map[pipelineProducer]bool, len(stages))
			for _, stage := range stages {
				p.legacyProducers[stage.producer()] = true
			}
			if p.Plan.DryRun {
				p.Plan.Pipeline = stages
			}
		}
		for _, stage := range stages {
			if store.FileClaimsOverlap(p.Plan.OutputPath, joined(p.project, stage.Output)) {
				return output.Usage("article output conflicts with legacy pipeline output "+stage.Output, "")
			}
		}
		for _, job := range jobs {
			if pathUnder(root, job.target) {
				for _, rule := range p.config.Pipeline {
					if filepath.Ext(job.target) == "."+rule.InputExtension {
						return imageRuleError(job.plan.Owner, job.plan.ID, "target is a legacy pipeline input "+job.plan.Target)
					}
				}
			}
			for _, stage := range stages {
				if store.FileClaimsOverlap(job.target, joined(p.project, stage.Output)) || store.PathsAlias(job.target, joined(p.project, stage.Input)) {
					return imageRuleError(job.plan.Owner, job.plan.ID, "target conflicts with legacy pipeline "+job.plan.Target)
				}
				for _, source := range job.sources {
					if store.FileClaimsOverlap(source, joined(p.project, stage.Output)) {
						return imageRuleError(job.plan.Owner, job.plan.ID, "source conflicts with legacy pipeline "+stage.Output)
					}
				}
			}
			if root == p.assets && pathUnder(root, job.target) {
				p.imageLocks[p.imageLockPath(job.target)] = true
			}
		}
		for _, record := range records {
			target := joined(p.project, record.Target)
			for _, stage := range stages {
				if store.FileClaimsOverlap(target, joined(p.project, stage.Output)) || store.PathsAlias(target, joined(p.project, stage.Input)) {
					return imageRuleError(record.Owner, record.Rule, "owned target conflicts with legacy pipeline "+record.Target)
				}
			}
			if root == p.assets && pathUnder(root, target) {
				p.imageLocks[p.imageLockPath(target)] = true
			}
		}
	}
	return nil
}

func pathUnder(root, path string) bool {
	_, ok := pathBelow(root, path)
	return ok
}

func pathBelow(root, path string) (string, bool) {
	relative, err := filepath.Rel(root, path)
	if err == nil && model.ImageRelativePath(filepath.ToSlash(relative)) {
		return filepath.Join(root, relative), true
	}
	for ancestor := filepath.Dir(path); ancestor != filepath.Dir(ancestor); ancestor = filepath.Dir(ancestor) {
		if store.PathsAlias(root, ancestor) {
			relative, err := filepath.Rel(ancestor, path)
			if err == nil && model.ImageRelativePath(filepath.ToSlash(relative)) {
				return filepath.Join(root, relative), true
			}
		}
	}
	return "", false
}
