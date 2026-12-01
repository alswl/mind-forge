package deck

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDeckLocalImageConfinement(t *testing.T) {
	project := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(project, "assets"), 0o755))
	const safe = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1 1"><defs><path id="line" d="M0 0"/></defs><use href="#line"/></svg>`
	const active = `<svg xmlns="http://www.w3.org/2000/svg"><use href="https://example.invalid/s.svg#id"/></svg>`
	require.NoError(t, os.WriteFile(filepath.Join(project, "assets", "plain svg.svg"), []byte(safe), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(project, "assets", "active.svg"), []byte(active), 0o600))
	require.NoError(t, os.Symlink("plain svg.svg", filepath.Join(project, "assets", "alias.svg")))
	root, err := os.OpenRoot(project)
	require.NoError(t, err)
	defer root.Close()
	inputs := []string{"assets"}
	source := "outputs/annual/slides.md"
	cache := make(map[string]string)
	image, err := localImage(root, inputs, source, "../../assets/plain%20svg.svg", cache)
	require.NoError(t, err)
	require.Equal(t, "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString([]byte(safe)), image)
	for _, test := range []struct{ ref, want string }{
		{"../../assets/active.svg", "expected local href"},
		{"../../assets/alias.svg", "symlinks are not supported"},
		{"../../../outside.svg", "outside the project input roots"},
		{"../../assets/plain%20svg.svg?external=1", "without a query or fragment"},
	} {
		_, err := localImage(root, inputs, source, test.ref, cache)
		require.ErrorContains(t, err, test.want)
	}
	require.ErrorContains(t, checkInputRoot(project, "build"), "overlaps")
	require.NoError(t, os.MkdirAll(filepath.Join(project, deckDirectory), 0o755))
	require.NoError(t, os.Symlink(deckDirectory, filepath.Join(project, "alias")))
	require.ErrorContains(t, checkInputRoot(project, "alias"), "overlaps")
}

func TestDeckBitmapRequiresDecodablePixels(t *testing.T) {
	var pngData, jpegData bytes.Buffer
	pixel := image.NewRGBA(image.Rect(0, 0, 2, 2))
	require.NoError(t, png.Encode(&pngData, pixel))
	require.NoError(t, jpeg.Encode(&jpegData, pixel, nil))
	webpData, err := base64.StdEncoding.DecodeString("UklGRjwAAABXRUJQVlA4IDAAAADQAQCdASoCAAIAAgA0JaACdLoB+AADsAD+8MQL/yC5YXXI1/8gP+QH/ID/+PIAAAA=")
	require.NoError(t, err)

	for _, test := range []struct {
		name          string
		valid, broken []byte
	}{
		{"png", pngData.Bytes(), pngData.Bytes()[:40]},
		{"jpeg", jpegData.Bytes(), jpegData.Bytes()[:jpegData.Len()-8]},
		{"webp", webpData, webpData[:32]},
	} {
		t.Run(test.name, func(t *testing.T) {
			encoded, err := encodeImage(test.valid, "pixel."+test.name)
			require.NoError(t, err)
			require.Contains(t, encoded, "data:image/"+test.name+";base64,")
			_, _, err = image.DecodeConfig(bytes.NewReader(test.broken))
			require.NoError(t, err, "the broken file must retain a readable header")
			_, err = encodeImage(test.broken, "pixel."+test.name)
			require.ErrorContains(t, err, "invalid image/"+test.name)
		})
	}
}

func TestDeckBitmapPixelLimit(t *testing.T) {
	var raw bytes.Buffer
	require.NoError(t, png.Encode(&raw, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	data := raw.Bytes()
	binary.BigEndian.PutUint32(data[16:20], 4097)
	binary.BigEndian.PutUint32(data[20:24], 4097)
	binary.BigEndian.PutUint32(data[29:33], crc32.ChecksumIEEE(data[12:29]))
	_, err := encodeImage(data, "large.png")
	require.ErrorContains(t, err, "pixel limit")
}
