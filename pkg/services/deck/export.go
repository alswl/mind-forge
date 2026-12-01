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
		return Artifact{}, err
	}
	relative, err := deckTarget(project, request.CWD, request.Destination)
	if err != nil {
		return Artifact{}, err
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return Artifact{}, err
	}
	defer root.Close()
	previous, err := inspectTarget(root, relative)
	if err != nil {
		return Artifact{}, output.Usage(err.Error(), "")
	}
	inputs, err := inputRoots(root, project)
	if err != nil {
		return Artifact{}, output.Usage(err.Error(), "")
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
		return Artifact{}, output.Usage(err.Error(), "")
	}
	inputs = append(inputs, sourceRoot)
	pages, err := PrepareRender(ctx, request.Repo, project, selection)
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
	warning, err := publishDeck(ctx, root, relative, previous, raw)
	if err != nil {
		var failure *output.Error
		if errors.As(err, &failure) {
			return Artifact{}, err
		}
		return Artifact{}, &output.Error{Kind: "deck_publish_failed", Message: err.Error(), Cause: err}
	}
	artifact := Artifact{
		Target: item.Identity, Output: filepath.Join(project, relative), Size: len(raw),
		Digest: fmt.Sprintf("%x", sha256.Sum256(raw)), PageIDs: make([]string, 0, len(pages)),
	}
	for _, page := range pages {
		artifact.PageIDs = append(artifact.PageIDs, page.ID)
	}
	if warning != "" {
		artifact.Warnings = []string{warning}
	}
	return artifact, nil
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
