//go:build darwin || linux

package upgrade

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/alswl/mind-forge/pkg/common/outcome"
	install "github.com/alswl/mind-forge/pkg/dal/upgrade"
	"github.com/alswl/mind-forge/pkg/services/versioncheck"
	"runtime"
)

type Result struct {
	Status    string   `json:"status"`
	Previous  string   `json:"previous_version"`
	Latest    string   `json:"latest_version"`
	Directory string   `json:"install_dir"`
	Commands  []string `json:"commands,omitempty"`
}

func Run(ctx context.Context, explicit string) (Result, error) {
	return run(ctx, explicit, nil)
}

func run(ctx context.Context, explicit string, transport http.RoundTripper) (Result, error) {
	result := Result{}
	suffix := install.Suffix()
	if suffix == "" {
		return result, manual("", fmt.Errorf("unsupported release platform"))
	}
	target, err := install.Locate(explicit)
	if err != nil {
		return result, manual(explicit, err)
	}
	defer target.Close()
	result.Directory = target.Dir
	pending, err := target.NeedsRecovery()
	if err != nil {
		return result, manual(target.Dir, err)
	}
	if pending {
		if err := target.Recover(); err != nil {
			return result, failure(target.Dir, "upgrade_recovery_required", err)
		}
	}
	before, err := target.Snapshot()
	if err != nil {
		return result, manual(target.Dir, err)
	}
	tag, err := before.PublishedTag(suffix)
	if err != nil {
		return result, manual(target.Dir, err)
	}
	if tag == "" {
		tag = target.VersionHint()
		if !versioncheck.StableTag(tag) {
			return result, manual(target.Dir, fmt.Errorf("no official stable release matches the installed files"))
		}
		old, err := versioncheck.ByTag(ctx, tag, transport)
		if err != nil {
			return result, manual(target.Dir, fmt.Errorf("could not verify installed release %s: %w", tag, err))
		}
		bundle, err := fetch(ctx, old, suffix, transport)
		if err != nil {
			return result, manual(target.Dir, err)
		}
		matching, err := before.Matches(bundle)
		if err := errors.Join(err, bundle.Close()); err != nil {
			return result, manual(target.Dir, err)
		}
		if !matching {
			return result, manual(target.Dir, fmt.Errorf("installed files differ from the official release %s", tag))
		}
	}
	latest, err := versioncheck.Latest(ctx, transport)
	if err != nil {
		return result, failure(target.Dir, "upgrade_release_failed", err)
	}
	comparison, err := versioncheck.CompareStable(strings.TrimPrefix(tag, "v"), latest.Tag)
	if err != nil {
		return result, failure(target.Dir, "upgrade_release_failed", err)
	}
	result.Previous, result.Latest = comparison.CurrentVersion, comparison.LatestVersion
	if comparison.Status != versioncheck.UpdateAvailable {
		result.Status = string(comparison.Status)
		return result, nil
	}
	bundle, err := fetch(ctx, latest, suffix, transport)
	if err != nil {
		var verification *install.VerificationError
		kind := "upgrade_download_failed"
		if errors.As(err, &verification) {
			kind = "upgrade_verification_failed"
		}
		return result, failure(target.Dir, kind, err)
	}
	defer bundle.Close()
	if before.Report != "" && bundle.Report == "" {
		return result, manual(target.Dir, fmt.Errorf("latest stable archive has no mf-report"))
	}
	if err := verify(ctx, bundle, result.Latest); err != nil {
		return result, failure(target.Dir, "upgrade_verification_failed", err)
	}
	if err := target.Apply(ctx, before, bundle, tag, latest.Tag); err != nil {
		return result, failure(target.Dir, "upgrade_write_failed", err)
	}
	result.Status = "upgraded"
	result.Commands = []string{"mf"}
	if bundle.Report != "" {
		result.Commands = append(result.Commands, "mf-report")
	}
	return result, nil
}

func fetch(ctx context.Context, release versioncheck.Release, suffix string, transport http.RoundTripper) (install.Bundle, error) {
	name := "mf-" + release.Tag + "-" + suffix + ".tar.gz"
	archive, err := asset(release, name, install.MaxArchive)
	if err != nil {
		return install.Bundle{}, err
	}
	checksums, err := asset(release, "checksums.txt", install.MaxChecksums)
	if err != nil {
		return install.Bundle{}, err
	}
	return install.FetchBundle(ctx, archive, checksums, suffix, transport)
}

func asset(release versioncheck.Release, name string, limit int64) (install.Asset, error) {
	canonical := "https://github.com/alswl/mind-forge/releases/download/" + url.PathEscape(release.Tag) + "/" + url.PathEscape(name)
	var match install.Asset
	for _, entry := range release.Assets {
		if entry.Name != name {
			continue
		}
		hash, prefix := strings.CutPrefix(entry.Digest, "sha256:")
		decoded, err := hex.DecodeString(hash)
		if match.Name != "" || release.ID <= 0 || entry.ID <= 0 || entry.State != "uploaded" || entry.Size <= 0 || entry.Size > limit ||
			!prefix || err != nil || len(decoded) != 32 || entry.URL != canonical {
			return match, &install.VerificationError{Cause: fmt.Errorf("invalid or duplicate release asset %s", name)}
		}
		match = install.Asset{Name: name, URL: canonical, Digest: entry.Digest, Size: entry.Size}
	}
	if match.Name == "" {
		return match, &install.VerificationError{Cause: fmt.Errorf("release asset missing: %s", name)}
	}
	return match, nil
}

func verify(ctx context.Context, bundle install.Bundle, want string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	primary, err := probe(ctx, bundle, bundle.MF, "version", "--json")
	if err != nil {
		return fmt.Errorf("mf version probe failed: %w", err)
	}
	var envelope struct {
		Status string
		Data   struct {
			Version      string
			Channel      string
			TargetTriple string `json:"target_triple"`
		}
	}
	if err := json.Unmarshal(primary, &envelope); err != nil || envelope.Status != "ok" || envelope.Data.Version != want ||
		envelope.Data.Channel != "release" || envelope.Data.TargetTriple != targetTriple() {
		return fmt.Errorf("mf version, release channel or platform does not match the official asset")
	}
	if bundle.Report != "" {
		report, err := probe(ctx, bundle, bundle.Report, "--version")
		if err != nil {
			return fmt.Errorf("mf-report version probe failed: %w", err)
		}
		if strings.TrimSpace(string(report)) != "mf-report version "+want {
			return fmt.Errorf("mf-report version does not match mf")
		}
	}
	return nil
}

func probe(ctx context.Context, bundle install.Bundle, path string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = bundle.Directory
	cmd.Env = bundle.ProbeEnvironment()
	return cmd.Output()
}

func manual(dir string, cause error) error {
	hint := "Use the official manual installation instructions: " + versioncheck.InstallURL
	return &outcome.Error{Kind: "upgrade_manual_required", Lifecycle: true, Message: message(dir, cause), Hint: &hint, Cause: cause}
}

func failure(dir, kind string, cause error) error {
	var stage *install.StageError
	if errors.As(cause, &stage) {
		kind = stage.Kind
	}
	if kind == "upgrade_manual_required" {
		return manual(dir, cause)
	}
	hint := "Check network access or installation permissions and retry. Manual instructions: " + versioncheck.InstallURL
	switch kind {
	case "upgrade_locked":
		hint = "Wait for the installer to exit. Inspect the lock at " + dir + "/.mf-install.lock if it persists."
	case "upgrade_recovery_required", "upgrade_commit_uncertain":
		hint = "Check both command versions and preserve " + dir + "/.mf-upgrade for recovery before retrying."
	}
	return &outcome.Error{Kind: kind, Message: message(dir, cause), Hint: &hint, Cause: cause}
}

func message(dir string, cause error) string {
	if dir == "" {
		return cause.Error()
	}
	return fmt.Sprintf("upgrade at %q: %v", dir, cause)
}

func targetTriple() string {
	suffix := install.Suffix()
	cpu, _, _ := strings.Cut(suffix, "-")
	system := runtime.GOOS
	if system == "darwin" {
		system = "macos"
	}
	return cpu + "-" + system
}
