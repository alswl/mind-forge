package upgrade

import (
	"archive/tar"
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnpackAllowsOnlyUniqueRegularPlatformMembers(t *testing.T) {
	const suffix = "aarch64-apple-darwin"
	const primary = "mf-" + suffix
	const report = "mf-report-" + suffix
	for _, tc := range []struct {
		name    string
		members []tar.Header
		tail    string
		valid   bool
	}{
		{"pair", []tar.Header{{Name: primary, Size: 1}, {Name: report, Size: 1}}, "\x00", true},
		{"missing primary", []tar.Header{{Name: report, Size: 1}}, "", false},
		{"duplicate", []tar.Header{{Name: primary, Size: 1}, {Name: primary, Size: 1}}, "", false},
		{"foreign member", []tar.Header{{Name: primary, Size: 1}, {Name: "../mf-report", Size: 1}}, "", false},
		{"symlink", []tar.Header{{Name: primary, Typeflag: tar.TypeSymlink, Linkname: "/tmp/other"}}, "", false},
		{"trailing data", []tar.Header{{Name: primary, Size: 1}}, "extra", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var raw bytes.Buffer
			writer := tar.NewWriter(&raw)
			for _, member := range tc.members {
				require.NoError(t, writer.WriteHeader(&member))
				if member.Size != 0 {
					_, err := writer.Write([]byte("x"))
					require.NoError(t, err)
				}
			}
			require.NoError(t, writer.Close())
			raw.WriteString(tc.tail)
			bundle, err := unpack(context.Background(), &raw, t.TempDir(), suffix)
			if !tc.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			for _, path := range []string{bundle.MF, bundle.Report} {
				got, err := os.ReadFile(path)
				require.NoError(t, err)
				require.Equal(t, "x", string(got))
			}
		})
	}
}
