package versioncheck

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	latestReleaseURL = "https://api.github.com/repos/alswl/mind-forge/releases/latest"
	InstallURL       = "https://github.com/alswl/mind-forge/blob/master/docs/guide/install.md"
	maxReleaseBody   = 1 << 20
	checkTimeout     = 5 * time.Second
)

type Status string

const (
	UpdateAvailable Status = "update_available"
	UpToDate        Status = "up_to_date"
	Ahead           Status = "ahead"
)

type Result struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	Status         Status `json:"status"`
	UpgradeURL     string `json:"upgrade_url,omitempty"`
}

func Check(ctx context.Context, current string) (Result, error) {
	return check(ctx, current, nil)
}

func check(ctx context.Context, current string, transport http.RoundTripper) (Result, error) {
	local, ok := parseSemver(current)
	if !ok {
		return Result{}, fmt.Errorf("invalid local version %q", current)
	}
	release, err := fetchRelease(ctx, latestReleaseURL, transport)
	if err != nil {
		return Result{}, err
	}
	return compare(current, local, strings.TrimPrefix(release.Tag, "v")), nil
}

func compare(current string, local semver, latest string) Result {
	stable, _ := parseSemver(latest)

	result := Result{CurrentVersion: current, LatestVersion: latest, Status: UpToDate}
	switch local.compareStable(stable) {
	case -1:
		result.Status = UpdateAvailable
		result.UpgradeURL = InstallURL
	case 1:
		result.Status = Ahead
	}
	return result
}

type semver struct {
	core       [3]string
	prerelease bool
}

var semverPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

func parseSemver(value string) (semver, bool) {
	parts := semverPattern.FindStringSubmatch(value)
	if parts == nil {
		return semver{}, false
	}
	for id := range strings.SplitSeq(parts[4], ".") {
		if len(id) > 1 && id[0] == '0' && strings.Trim(id, "0123456789") == "" {
			return semver{}, false
		}
	}
	return semver{core: [3]string{parts[1], parts[2], parts[3]}, prerelease: parts[4] != ""}, true
}

func (local semver) compareStable(stable semver) int {
	for i, component := range local.core {
		other := stable.core[i]
		// Valid core numbers have no leading zeroes and can exceed Go integer sizes.
		if order := cmp.Compare(len(component), len(other)); order != 0 {
			return order
		}
		if order := cmp.Compare(component, other); order != 0 {
			return order
		}
	}
	if local.prerelease {
		return -1
	}
	return 0
}
