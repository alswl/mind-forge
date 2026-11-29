package build

import "github.com/alswl/mind-forge/pkg/common/markdown"

type PrivateWarning struct {
	StartLine int
}

// StripPrivateCallouts keeps fenced examples literal and reports quoted continuations.
func StripPrivateCallouts(content string) (string, []PrivateWarning) {
	body, continuations := markdown.StripPrivateCallouts(content)
	warnings := make([]PrivateWarning, 0, len(continuations))
	for _, note := range continuations {
		warnings = append(warnings, PrivateWarning{StartLine: note.StartLine})
	}
	return body, warnings
}
