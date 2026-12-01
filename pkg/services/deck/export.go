package deck

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	output "github.com/alswl/mind-forge/pkg/common/outcome"
	app "github.com/alswl/mind-forge/pkg/config"
	dal "github.com/alswl/mind-forge/pkg/dal/report"
	"github.com/alswl/mind-forge/pkg/services/content"
	"github.com/alswl/mind-forge/pkg/services/report"
)

const deckDirectory = "build/decks"

type Artifact struct {
	Target   string   `json:"target"`
	Output   string   `json:"output"`
	PageIDs  []string `json:"page_ids"`
	Size     int      `json:"size_bytes"`
	Digest   string   `json:"artifact_sha256"`
	Warnings []string `json:"-"`
}

type BuildRequest struct {
	Repo, CWD, Selector, Destination string
	Project, Page                    *string
}

// Build resolves, validates and atomically publishes an offline deck document.
func Build(ctx context.Context, request BuildRequest, worker report.Worker) (Artifact, error) {
	if err := ctx.Err(); err != nil {
		return Artifact{}, err
	}
	project, err := content.ProjectFor(request.Repo, request.CWD, request.Project, &request.Selector)
	if err != nil {
		return Artifact{}, fmt.Errorf("resolve deck project: %w", err)
	}
	relative, err := deckTarget(project, request.CWD, request.Destination)
	if err != nil {
		return Artifact{}, err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return Artifact{}, fmt.Errorf("open deck project %q: %w", project, err)
	}
	defer root.Close()
	destination, err := dal.InspectPublication(root, relative)
	if err != nil {
		return Artifact{}, publicationError(relative, err)
	}
	config, err := content.ConfigFor(project)
	if err != nil {
		return Artifact{}, fmt.Errorf("read deck project configuration: %w", err)
	}
	layout, err := app.ResolveAndValidateLayout(project, config)
	if err != nil {
		return Artifact{}, err
	}
	inputs, err := inputRoots(root, project, layout)
	if err != nil {
		return Artifact{}, deckPathError(err)
	}
	pageID := ""
	if request.Page != nil {
		pageID = *request.Page
		if strings.TrimSpace(pageID) == "" {
			return Artifact{}, output.Usage("--page requires a page ID", "")
		}
	}
	item, selection, err := LoadPages(ctx, request.Repo, project, request.Selector, pageID)
	if err != nil {
		return Artifact{}, err
	}
	sourceRoot := filepath.Dir(item.Path)
	if err := checkInputRoot(project, sourceRoot); err != nil {
		return Artifact{}, deckPathError(err)
	}
	inputs = append(inputs, sourceRoot)
	pages, err := prepareRender(ctx, request.Repo, project, selection, root, config, layout)
	if err == nil {
		err = embedResources(ctx, root, inputs, selection, pages, worker)
	}
	if err != nil {
		return Artifact{}, renderError(err)
	}
	raw, err := report.DeckDocument(ctx, worker, pages, item.Name)
	if err != nil {
		return Artifact{}, renderError(err)
	}
	publication, err := destination.Publish(ctx, raw)
	if err != nil {
		return Artifact{}, publicationError(relative, err)
	}
	artifact := Artifact{
		Target: item.Identity, Output: filepath.Join(project, relative), Size: len(raw),
		Digest: fmt.Sprintf("%x", sha256.Sum256(raw)), PageIDs: make([]string, 0, len(pages)),
	}
	for _, page := range pages {
		artifact.PageIDs = append(artifact.PageIDs, page.ID)
	}
	if publication.PostCommitError != nil {
		artifact.Warnings = []string{fmt.Sprintf("published %s but could not finish syncing or cleaning up: %v", relative, publication.PostCommitError)}
	}
	return artifact, nil
}

func deckPathError(err error) error {
	var unsafe *dal.UnsafePathError
	if errors.As(err, &unsafe) {
		return &output.Error{Kind: "usage", Message: err.Error(), Cause: err}
	}
	return err
}

func publicationError(relative string, err error) error {
	err = deckPathError(err)
	var failure *output.Error
	if errors.As(err, &failure) {
		return err
	}
	return &output.Error{Kind: "deck_publish_failed", Message: fmt.Sprintf("deck output %q: %v", relative, err), Cause: err}
}

func deckTarget(project, cwd, destination string) (string, error) {
	if destination == "" {
		return "", output.Usage("provide an output path with --out", "")
	}
	target := filepath.Clean(destination)
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	rel, err := filepath.Rel(project, target)
	if err != nil || !isUnder(filepath.FromSlash(deckDirectory), rel) ||
		rel == filepath.FromSlash(deckDirectory) || filepath.Ext(rel) != ".html" {
		return "", output.Usage("deck output must be an .html file under the project build/decks directory", "")
	}
	return rel, nil
}

func renderError(err error) error {
	switch {
	case errors.Is(err, report.ErrInvalid):
		return &output.Error{Kind: "deck_render_failed", Message: err.Error(), Cause: err}
	case errors.Is(err, report.ErrUnavailable):
		return &output.Error{Kind: "deck_worker_unavailable", Message: err.Error(), Cause: err}
	default:
		return err
	}
}
