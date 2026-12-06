//go:build darwin || linux

package upgrade

import (
	"crypto/sha256"
	"debug/buildinfo"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed published_members.json
var publishedMembers []byte

type publishedMember struct {
	Tag    string `json:"tag"`
	Target string `json:"target"`
	MF     string `json:"mf_sha256"`
	Report string `json:"mf_report_sha256"`
}

func Suffix() string {
	cpu := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[runtime.GOARCH]
	system := map[string]string{"darwin": "apple-darwin", "linux": "unknown-linux-gnu"}[runtime.GOOS]
	if cpu == "" || system == "" {
		return ""
	}
	return cpu + "-" + system
}

func (s Snapshot) PublishedTag(suffix string) (string, error) {
	var rows []publishedMember
	if err := json.Unmarshal(publishedMembers, &rows); err != nil {
		return "", err
	}
	var tag string
	for _, row := range rows {
		if row.Target != suffix || row.MF != s.MF {
			continue
		}
		if row.Report != s.Report {
			return "", fmt.Errorf("mf-report does not match the same official archive")
		}
		if tag != "" && tag != row.Tag {
			return "", fmt.Errorf("official publisher index is ambiguous")
		}
		tag = row.Tag
	}
	return tag, nil
}

func (t *Target) VersionHint() string {
	file, err := t.root.Open("mf")
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := buildinfo.Read(file)
	if err != nil {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key != "-ldflags" {
			continue
		}
		for _, field := range strings.Fields(setting.Value) {
			if _, value, ok := strings.Cut(field, "/internal/version.Version="); ok {
				return strings.Trim(value, "'\"")
			}
		}
	}
	return ""
}

func (s Snapshot) Matches(bundle Bundle) (bool, error) {
	mf, err := fileDigest(bundle.MF)
	if err != nil {
		return false, err
	}
	report, err := fileDigest(bundle.Report)
	return mf == s.MF && report == s.Report, err
}

func fileDigest(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil)), err
}

func (b Bundle) ProbeEnvironment() []string {
	return []string{"HOME=" + b.Directory, "TMPDIR=" + b.Directory, "XDG_CONFIG_HOME=" + filepath.Join(b.Directory, "config"), "PATH=/usr/bin:/bin", "LC_ALL=C"}
}
