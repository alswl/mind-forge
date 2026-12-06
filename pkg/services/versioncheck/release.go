package versioncheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type Asset struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
	State  string `json:"state"`
	URL    string `json:"browser_download_url"`
}

type Release struct {
	ID         int64   `json:"-"`
	Tag        string  `json:"tag_name"`
	Draft      *bool   `json:"draft"`
	Prerelease *bool   `json:"prerelease"`
	Assets     []Asset `json:"-"`
	rawID      json.RawMessage
	rawAssets  json.RawMessage
}

func Latest(ctx context.Context, transport http.RoundTripper) (Release, error) {
	release, err := fetchRelease(ctx, latestReleaseURL, transport)
	return decodeAssets(release, err)
}

func ByTag(ctx context.Context, tag string, transport http.RoundTripper) (Release, error) {
	if !StableTag(tag) {
		return Release{}, fmt.Errorf("invalid stable release tag %q", tag)
	}
	release, err := fetchRelease(ctx, strings.TrimSuffix(latestReleaseURL, "latest")+"tags/"+url.PathEscape(tag), transport)
	if err == nil && release.Tag != tag {
		return Release{}, fmt.Errorf("GitHub returned a different release tag")
	}
	return decodeAssets(release, err)
}

func StableTag(tag string) bool {
	version, tagged := strings.CutPrefix(tag, "v")
	parsed, valid := parseSemver(version)
	return tagged && valid && !parsed.prerelease
}

func CompareStable(current, latestTag string) (Result, error) {
	local, ok := parseSemver(current)
	if !ok || local.prerelease || !StableTag(latestTag) {
		return Result{}, fmt.Errorf("invalid stable version comparison")
	}
	return compare(current, local, strings.TrimPrefix(latestTag, "v")), nil
}

func fetchRelease(ctx context.Context, endpoint string, transport http.RoundTripper) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return Release{}, fmt.Errorf("requesting the latest release from GitHub: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub latest release request returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxReleaseBody+1))
	if err != nil {
		return Release{}, fmt.Errorf("reading the GitHub release response: %w", err)
	}
	if len(body) > maxReleaseBody {
		return Release{}, fmt.Errorf("GitHub release response exceeds %d bytes", maxReleaseBody)
	}

	var document struct {
		Release
		ID     json.RawMessage `json:"id"`
		Assets json.RawMessage `json:"assets"`
	}
	if err := json.Unmarshal(body, &document); err != nil {
		return Release{}, fmt.Errorf("invalid GitHub release JSON: %w", err)
	}
	release := document.Release
	release.rawID, release.rawAssets = document.ID, document.Assets
	if !StableTag(release.Tag) || release.Draft == nil || *release.Draft || release.Prerelease == nil || *release.Prerelease {
		return Release{}, fmt.Errorf("GitHub response does not identify a published stable SemVer release")
	}
	return release, nil
}

func decodeAssets(release Release, err error) (Release, error) {
	if err != nil {
		return Release{}, err
	}
	if err := json.Unmarshal(release.rawID, &release.ID); err != nil || release.ID <= 0 {
		return Release{}, fmt.Errorf("GitHub release has an invalid ID")
	}
	if len(release.rawAssets) == 0 {
		return Release{}, fmt.Errorf("GitHub release has no asset list")
	}
	if err := json.Unmarshal(release.rawAssets, &release.Assets); err != nil {
		return Release{}, fmt.Errorf("invalid GitHub release assets: %w", err)
	}
	return release, nil
}
