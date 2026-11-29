package publish

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/alswl/mind-forge/pkg/common/task"
	"github.com/alswl/mind-forge/pkg/services/build"
)

func confirmRevision(root, project, selector string, opts RunOptions) (model.PublicationEvidence, error) {
	var record model.PublicationEvidence
	ctx := task.Context(opts.Context)
	prepared, err := build.Prepare(root, project, selector, build.Options{Context: ctx})
	if err != nil {
		return record, err
	}
	if prepared.Location == nil || prepared.Location.Identity != selector {
		return record, output.Usage("revision confirmation requires the exact Mind Output identity", "use the identity returned by mf output show")
	}
	body, revision, _, err := prepared.RenderWithRevision()
	if err != nil {
		return record, err
	}
	if revision != *opts.Revision {
		return record, problem("stale_revision", "the current Output revision is "+revision, "review and confirm the current revision")
	}
	digest := markdown.Digest(body)
	if opts.ExpectedPayload != nil && *opts.ExpectedPayload != digest {
		return record, problem("stale_payload", "the rendered Markdown differs from the supplied digest", "inspect the current Markdown before confirming")
	}
	existing, err := readConfirmation(project, selector, revision)
	if err != nil {
		return record, err
	}
	if existing != nil {
		if existing.ArtifactDigest != digest {
			return record, problem("changed_payload", "the Markdown build differs from the bytes already confirmed for this revision", "inspect and explicitly approve the changed bytes for the selected target")
		}
		return *existing, nil
	}
	path, err := confirmationPath(project, selector, revision)
	if err != nil {
		return record, err
	}
	if err := ctx.Err(); err != nil {
		return record, err
	}
	record = model.PublicationEvidence{Identity: selector, Revision: revision, ArtifactDigest: digest, ApprovedAt: time.Now().UTC().Format(time.RFC3339Nano)}
	return record, writeEvidence(path, record)
}

func confirmationPath(project, identity, revision string) (string, error) {
	dir, err := evidenceDirectory(project, identity)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, digestKey(revision)+".confirmation"), nil
}

func readConfirmation(project, identity, revision string) (*model.PublicationEvidence, error) {
	path, err := confirmationPath(project, identity, revision)
	if err != nil {
		return nil, err
	}
	record, err := readEvidence(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if record.Identity != identity || record.Revision != revision || record.ApprovedAt == "" ||
		record.ArtifactDigest == "" || record.Target != "" || record.Destination != "" ||
		record.PayloadDigest != "" || record.PublishedAt != "" {
		return nil, problem("invalid_publication_evidence", "invalid revision confirmation: "+path, "")
	}
	return &record, nil
}
