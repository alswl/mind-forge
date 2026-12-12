package publish

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/dal/store"
	"github.com/alswl/mind-forge/pkg/services/build"
	"github.com/alswl/mind-forge/pkg/services/content"
)

type EvidenceResult struct {
	model.PublicationEvidence
	DestinationVerified bool `json:"destination_verified"`
}

type StatusView struct {
	Identity                    string                     `json:"identity"`
	CurrentRevision             string                     `json:"current_revision"`
	Revision                    string                     `json:"revision"`
	Target                      *string                    `json:"target,omitempty"`
	State                       string                     `json:"state"`
	Records                     []EvidenceResult           `json:"records"`
	Confirmation                *model.PublicationEvidence `json:"confirmation,omitempty"`
	CurrentArtifactDigest       string                     `json:"current_artifact_sha256,omitempty"`
	ConfirmationMatchesArtifact *bool                      `json:"confirmation_matches_artifact,omitempty"`
}

// Ready records a revision confirmation or approval of an exact local payload.
func Ready(root, project, selector string, opts RunOptions) (model.PublicationEvidence, error) {
	if opts.Revision == nil || *opts.Revision == "" {
		return model.PublicationEvidence{}, output.Usage("publish ready requires --revision", "")
	}
	if opts.IncludeImageSources && (opts.Target == nil || *opts.Target == "" || opts.ExpectedPayload == nil || *opts.ExpectedPayload == "") {
		return model.PublicationEvidence{}, output.Usage("publish ready with --include-image-sources requires --target and --payload-sha256", "preview the exact local payload first")
	}
	if opts.Target == nil {
		if opts.FromConfirmation || opts.StripFrontMatter || opts.KeepFrontMatter {
			return model.PublicationEvidence{}, output.Usage("binding confirmation and front-matter overrides require --target", "")
		}
		return confirmRevision(root, project, selector, opts)
	}
	opts.approve, opts.DryRun = true, false
	run, _, _, err := Run(root, project, selector, opts)
	if err != nil {
		return model.PublicationEvidence{}, err
	}
	return *run.Local.Receipt, nil
}

func guardedLocal(ctx context.Context, root, project string, config *model.MindConfig, article model.Article, selected model.Output, opts RunOptions, local *model.LocalRunOutcome, warnings *[]string) error {
	prepared, err := build.Prepare(root, project, selected.Identity, build.Options{Context: ctx})
	if err != nil {
		return err
	}
	body, revision, _, err := prepared.RenderWithRevision()
	if err != nil {
		return err
	}
	if opts.Revision != nil && revision != *opts.Revision {
		return problem("stale_revision", "the current Output revision is "+revision, "review and approve the current revision")
	}
	raw, err := readText(local.Source)
	if err != nil {
		return err
	}
	if raw != body {
		return problem("stale_artifact", "the build artifact does not match the current Output and build inputs", "rebuild and review the default Markdown artifact")
	}
	if local.Destination == prepared.Plan.OutputPath {
		return output.Usage("local publication destination overlaps the build artifact", "choose a separate publication destination")
	}
	payload, included, err := prepareLocalPayload(ctx, raw, project, config, article, &selected, opts, local)
	if err != nil {
		return err
	}
	record := model.PublicationEvidence{
		Identity: selected.Identity, Revision: revision, Target: local.TargetName,
		Destination: local.Destination, PayloadDigest: local.PayloadDigest, IncludeImageSources: included,
	}
	local.Revision = revision
	if opts.DryRun {
		return nil
	}
	if opts.FromConfirmation {
		confirmation, err := readConfirmation(project, record.Identity, record.Revision)
		if err != nil {
			return err
		}
		if confirmation == nil {
			return problem("confirmation_required", "no author confirmation matches this Output revision", "confirm the current revision before binding it to a target")
		}
		if confirmation.ArtifactDigest != record.PayloadDigest {
			return problem("changed_payload", "the target payload differs from the confirmed Markdown bytes", "show the author the changed payload and get explicit approval for it")
		}
	}
	path, err := evidencePath(project, record)
	if err != nil {
		return err
	}
	old, err := readEvidence(path)
	switch {
	case err == nil:
		if evidenceKey(old) != evidenceKey(record) || old.ApprovedAt == "" {
			return problem("invalid_publication_evidence", "invalid approval record: "+path, "")
		}
		record = old
	case !errors.Is(err, os.ErrNotExist):
		return err
	case !opts.approve:
		return problem("approval_required", "no approval matches this Output revision, target, destination and payload", "review the current artifact and record the author's approval with mf publish ready")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if opts.approve {
		if record.ApprovedAt == "" {
			record.ApprovedAt = time.Now().UTC().Format(time.RFC3339Nano)
			if err := writeEvidence(path, record); err != nil {
				return err
			}
		}
		local.Receipt = &record
		return nil
	}
	if record.PublishedAt != "" && verifiedDestination(record) {
		local.Receipt = &record
		local.Result = "published"
		return nil
	}
	record.PublishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	warning, err := deliverLocal(path, record, payload, opts.Force, persistReceipt)
	if err != nil {
		return err
	}
	if warning != "" {
		*warnings = append(*warnings, warning)
	}
	local.Receipt = &record
	local.Result = "published"
	return nil
}

func Status(ctx context.Context, root, project, selector string, target, revision *string) (StatusView, error) {
	prepared, err := build.Prepare(root, project, selector, build.Options{Context: ctx})
	if err != nil {
		return StatusView{}, err
	}
	if prepared.Location == nil {
		return StatusView{}, output.Usage("publish status requires a Mind Output", "")
	}
	current, err := prepared.Revision()
	if err != nil {
		return StatusView{}, err
	}
	view := StatusView{Identity: prepared.Location.Identity, CurrentRevision: current, Revision: current, Target: target, State: "draft", Records: []EvidenceResult{}}
	if revision != nil {
		view.Revision = *revision
	}
	dir, err := evidenceDirectory(project, view.Identity)
	if err != nil {
		return StatusView{}, err
	}
	if target == nil {
		view.Confirmation, err = readConfirmation(project, view.Identity, view.Revision)
		if err != nil {
			return StatusView{}, err
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return view, nil
	}
	if err != nil {
		return StatusView{}, err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return StatusView{}, err
		}
		if filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		record, err := readEvidence(filepath.Join(dir, entry.Name()))
		if err != nil {
			return StatusView{}, err
		}
		if record.Identity != view.Identity || record.Revision != view.Revision || target != nil && record.Target != *target {
			continue
		}
		if entry.Name() != evidenceKey(record)+".json" || record.ApprovedAt == "" {
			return StatusView{}, problem("invalid_publication_evidence", "invalid approval record: "+entry.Name(), "")
		}
		verified := record.PublishedAt != "" && verifiedDestination(record)
		view.Records = append(view.Records, EvidenceResult{record, verified})
		if record.PublishedAt != "" {
			view.State = "published"
		} else if view.State == "draft" && current == record.Revision && currentApproval(ctx, root, project, record) {
			view.State = "ready"
		}
	}
	if view.Confirmation != nil && view.Revision == current {
		body, renderedRevision, _, err := prepared.RenderWithRevision()
		if err != nil {
			return StatusView{}, err
		}
		view.CurrentArtifactDigest = markdown.Digest(body)
		matches := renderedRevision == current && view.CurrentArtifactDigest == view.Confirmation.ArtifactDigest
		view.ConfirmationMatchesArtifact = &matches
		if view.State == "draft" && matches {
			view.State = "ready"
		}
	}
	return view, nil
}

func currentApproval(ctx context.Context, root, project string, record model.PublicationEvidence) bool {
	// An approval can bind either explicit front-matter policy or the project default.
	for _, opts := range []RunOptions{
		{}, {StripFrontMatter: true}, {KeepFrontMatter: true},
	} {
		opts.Context, opts.Revision, opts.Target, opts.DryRun = ctx, &record.Revision, &record.Target, true
		opts.IncludeImageSources = record.IncludeImageSources
		run, _, _, err := Run(root, project, record.Identity, opts)
		if err == nil && run.Local.Destination == record.Destination && run.Local.PayloadDigest == record.PayloadDigest {
			return true
		}
	}
	return false
}

func verifiedDestination(record model.PublicationEvidence) bool {
	info, err := os.Lstat(record.Destination)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	raw, err := readText(record.Destination)
	return err == nil && markdown.Digest(raw) == record.PayloadDigest
}

func evidenceDirectory(project, identity string) (string, error) {
	return content.CheckedPath(project, ".mind-forge/publication/"+digestKey(identity))
}

func evidencePath(project string, record model.PublicationEvidence) (string, error) {
	dir, err := evidenceDirectory(project, record.Identity)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, evidenceKey(record)+".json"), nil
}

func evidenceKey(record model.PublicationEvidence) string {
	return digestKey(strings.Join([]string{record.Identity, record.Revision, record.Target, record.Destination, record.PayloadDigest}, "\x00"))
}

func digestKey(value string) string {
	return strings.TrimPrefix(markdown.Digest(value), "sha256:")
}

func readEvidence(path string) (model.PublicationEvidence, error) {
	var record model.PublicationEvidence
	info, err := os.Lstat(path)
	if err != nil {
		return record, err
	}
	if !info.Mode().IsRegular() {
		return record, fmt.Errorf("publication evidence is not a regular file: %s", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return record, err
	}
	err = json.Unmarshal(raw, &record)
	return record, err
}

func writeEvidence(path string, record model.PublicationEvidence) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	raw, err := evidenceBytes(record)
	if err != nil {
		return err
	}
	return (store.AtomicWriter{}).Write(path, raw, 0600)
}

func evidenceBytes(record model.PublicationEvidence) ([]byte, error) {
	raw, err := json.MarshalIndent(record, "", "  ")
	return append(raw, '\n'), err
}
