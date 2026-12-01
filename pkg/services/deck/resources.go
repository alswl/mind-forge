package deck

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/model"
	dal "github.com/alswl/mind-forge/pkg/dal/report"
	"github.com/alswl/mind-forge/pkg/services/report"
	_ "golang.org/x/image/webp"
)

const maxImagePixels = 16 << 20

func encodeImage(raw []byte, path string) (string, error) {
	media := http.DetectContentType(raw)
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		if err := report.CheckDeckSVG(raw); err != nil {
			return "", err
		}
		media = "image/svg+xml"
	} else {
		if media != "image/png" && media != "image/jpeg" && media != "image/webp" {
			return "", fmt.Errorf("unsupported asset media type %s", media)
		}
		if err := validateBitmap(raw, media); err != nil {
			return "", err
		}
	}
	return "data:" + media + ";base64," + base64.StdEncoding.EncodeToString(raw), nil
}

func validateBitmap(raw []byte, media string) error {
	if media == "image/webp" && (len(raw) < 12 || uint64(binary.LittleEndian.Uint32(raw[4:8]))+8 != uint64(len(raw))) {
		return fmt.Errorf("invalid %s: inconsistent RIFF size", media)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("invalid %s: %w", media, err)
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > maxImagePixels/config.Height {
		return fmt.Errorf("invalid %s: dimensions %dx%d exceed the %d-pixel limit", media, config.Width, config.Height, maxImagePixels)
	}
	if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
		return fmt.Errorf("invalid %s: %w", media, err)
	}
	return nil
}
func inputRoots(root *os.Root, project string, layout model.EffectiveLayout) ([]string, error) {
	inputs := []string{"data", layout.Assets, layout.Articles, layout.Sources}
	for i, input := range inputs {
		if err := dal.Local(input); err != nil {
			return nil, err
		}
		inputs[i] = filepath.Clean(input)
		if err := checkInputRoot(project, inputs[i]); err != nil {
			return nil, err
		}
		if err := dal.Check(root, inputs[i], true); err != nil {
			return nil, fmt.Errorf("input root %q: %w", inputs[i], err)
		}
	}
	return inputs, nil
}

func checkInputRoot(project, input string) error {
	path := filepath.Join(project, input)
	output := filepath.Join(project, deckDirectory)
	invalid := &dal.UnsafePathError{Message: fmt.Sprintf("input root %q overlaps the deck output directory", input)}
	if overlap(path, output) {
		return invalid
	}
	resolved, err := canonicalRoot(path)
	if err != nil {
		return fmt.Errorf("resolve input root %q: %w", path, err)
	}
	resolvedOutput, err := canonicalRoot(output)
	if err != nil {
		return fmt.Errorf("resolve deck output root %q: %w", output, err)
	}
	if overlap(path, resolvedOutput) || overlap(resolved, output) || overlap(resolved, resolvedOutput) {
		return invalid
	}
	return nil
}

func overlap(first, second string) bool {
	// Treat case aliases as overlaps on a case-insensitive project filesystem.
	first, second = strings.ToLower(first), strings.ToLower(second)
	return isUnder(first, second) || isUnder(second, first)
}

// Resolve existing prefixes too, since an input or output root may be missing.
func canonicalRoot(path string) (string, error) {
	var suffix []string
	for current := path; ; current = filepath.Dir(current) {
		real, err := filepath.EvalSymlinks(current)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				real = filepath.Join(real, suffix[i])
			}
			return real, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(current) == current {
			return "", err
		}
		suffix = append(suffix, filepath.Base(current))
	}
}

func embedResources(ctx context.Context, root *os.Root, inputs []string, selection Selection, pages []report.DeckPage, worker report.Worker) error {
	resources, err := report.DeckResources(ctx, worker, pages)
	if err != nil {
		return err
	}
	cache := make(map[string]string)
	for i, page := range resources {
		for j, refs := range page {
			block := &pages[i].Blocks[j]
			for _, ref := range refs {
				if err := ctx.Err(); err != nil {
					return err
				}
				source := selection.Pages[i].Blocks[j].Source.Path
				value, err := localImage(root, inputs, source, ref, cache)
				if err != nil {
					return fmt.Errorf("%w: %s: resource %q: %w", report.ErrInvalid, block.Location, ref, err)
				}
				if block.Assets == nil {
					block.Assets = make(map[string]string)
				}
				block.Assets[ref] = value
			}
		}
	}
	return nil
}

func localImage(root *os.Root, inputs []string, source, ref string, cache map[string]string) (string, error) {
	link, err := url.Parse(ref)
	if err != nil || link.IsAbs() || link.Host != "" || link.RawQuery != "" || link.ForceQuery ||
		link.Fragment != "" || link.Path == "" || filepath.IsAbs(link.Path) || strings.ContainsAny(link.Path, "\\:\x00") {
		return "", fmt.Errorf("expected a local image path without a query or fragment")
	}
	path := filepath.Join(filepath.Dir(source), filepath.FromSlash(link.Path))
	for _, input := range inputs {
		if !isUnder(input, path) {
			continue
		}
		if value, ok := cache[path]; ok {
			return value, nil
		}
		raw, err := dal.Read(root, path)
		if err != nil {
			return "", err
		}
		value, err := encodeImage(raw, path)
		if err != nil {
			return "", err
		}
		cache[path] = value
		return value, nil
	}
	return "", fmt.Errorf("image path %q is outside the project input roots", path)
}
