package asset

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/alswl/mind-forge/pkg/common/model"
	output "github.com/alswl/mind-forge/pkg/common/outcome"
)

// Provenance carries a patch. Nil leaves a field alone and an empty value clears it.
type Provenance struct {
	SourceURL, Description *string
}

func (patch Provenance) Present() bool {
	return patch.SourceURL != nil || patch.Description != nil
}

func ValidSourceURL(value string) bool {
	if strings.ContainsFunc(value, func(char rune) bool {
		return unicode.IsControl(char) || unicode.IsSpace(char)
	}) {
		return false
	}
	parsed, err := url.Parse(value)
	return err == nil && (strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")) &&
		parsed.Hostname() != "" && parsed.User == nil
}

func ValidDescription(value string) bool {
	return strings.TrimSpace(value) != "" && !strings.ContainsFunc(value, func(char rune) bool {
		return unicode.IsControl(char) || unicode.In(char, unicode.Zl, unicode.Zp)
	})
}

func (patch Provenance) Validate() error {
	if value := patch.SourceURL; value != nil && *value != "" && !ValidSourceURL(*value) {
		return output.Usage("--source-url requires an absolute HTTP or HTTPS URL without credentials", "pass an empty value to clear the source URL")
	}
	if value := patch.Description; value != nil && *value != "" && !ValidDescription(*value) {
		return output.Usage("--description requires nonempty single-line text without control characters", "pass an empty value to clear the description")
	}
	return nil
}

// Apply expects a validated patch and returns only the fields that changed.
func (patch Provenance) Apply(item *model.Asset) map[string]model.AssetFieldChange {
	changes := map[string]model.AssetFieldChange{}
	for _, field := range []struct {
		name    string
		value   *string
		current **string
	}{
		{"source_url", patch.SourceURL, &item.SourceURL},
		{"description", patch.Description, &item.Description},
	} {
		if field.value == nil {
			continue
		}
		next := strings.TrimSpace(*field.value)
		previous := *field.current
		if previous == nil && next == "" || previous != nil && *previous == next {
			continue
		}
		var updated *string
		if next != "" {
			updated = &next
		}
		*field.current = updated
		changes[field.name] = model.AssetFieldChange{From: previous, To: updated}
	}
	return changes
}
