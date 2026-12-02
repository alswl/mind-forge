package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/outcome"
)

func imageQuote(value string) string {
	raw, _ := json.Marshal(value)
	return string(bytes.ReplaceAll(raw, []byte{0x7f}, []byte(`\u007f`)))
}

func imagePlanLine(plan outcome.ImagePlan) string {
	sources, _ := json.Marshal(plan.Sources)
	return fmt.Sprintf("Image render owner=%s id=%s renderer=%s target=%s sources=%s failure=%s action=%s reason=%s",
		imageQuote(plan.Owner), imageQuote(plan.ID), imageQuote(plan.Renderer), imageQuote(plan.Target), sources, plan.Failure, plan.Action, plan.Reason)
}

func imagePlanForOutput(plan outcome.ImagePlan) outcome.ImagePlan {
	plan.Provenance = slices.Clone(plan.Provenance)
	slices.SortFunc(plan.Provenance, func(first, second outcome.ImageProvenance) int {
		return strings.Compare(first.Selector, second.Selector)
	})
	return plan
}

func ImagePlansForOutput(plans []outcome.ImagePlan) []outcome.ImagePlan {
	ordered := slices.Clone(plans)
	for index, plan := range ordered {
		ordered[index] = imagePlanForOutput(plan)
	}
	return ordered
}

func ImageResultsForOutput(results []outcome.ImageResult) []outcome.ImageResult {
	ordered := slices.Clone(results)
	for index, result := range ordered {
		ordered[index].ImagePlan = imagePlanForOutput(result.ImagePlan)
	}
	return ordered
}

func ImagePlanLines(plan outcome.ImagePlan) []string {
	plan = imagePlanForOutput(plan)
	lines := []string{imagePlanLine(plan)}
	for _, field := range plan.Provenance {
		lines = append(lines, fmt.Sprintf("  Metadata selector=%s type=%s path=%s key=%s",
			imageQuote(field.Selector), field.Type, imageQuote(field.Path), imageQuote(field.Key)))
	}
	return lines
}

func ImageResultLines(result outcome.ImageResult) []string {
	lines := ImagePlanLines(result.ImagePlan)
	kind, exit := "null", "null"
	if result.FailureKind != nil {
		kind = *result.FailureKind
	}
	if result.RendererExitCode != nil {
		exit = fmt.Sprint(*result.RendererExitCode)
	}
	lines[0] += fmt.Sprintf(" outcome=%s target_state=%s failure_kind=%s renderer_exit_code=%s",
		result.Outcome, result.TargetState, kind, exit)
	return lines
}
