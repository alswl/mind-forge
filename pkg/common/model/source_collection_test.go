package model

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

func TestSourceCollectionV1PreservesNestedExtensionsOnUpdate(t *testing.T) {
	var source Source
	require.NoError(t, yaml.Unmarshal([]byte(`name: originals
external_collection:
  version: 1
  descriptor_sha256: example
  entries:
    - kind: external
      url: https://example.test/
      label: Example
      description: Evidence
      annotation: {origin: imported}
      verification: {status: unverified, probe: [custom]}
      snapshot: {sha256: example, size: 1, file: example, provenance: retained}
`), &source))
	source.Collection.Entries[0].Verification = SourceCollectionVerification{Status: "valid"}
	for _, encode := range []func(any) ([]byte, error){yaml.Marshal, json.Marshal} {
		raw, err := encode(source)
		require.NoError(t, err)
		for _, field := range []string{"annotation", "origin", "probe", "custom", "provenance", "retained", "valid"} {
			require.Contains(t, string(raw), field)
		}
	}
}
