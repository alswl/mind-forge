package outcome

type ImageProvenance struct {
	Selector string `json:"selector"`
	Type     string `json:"type"`
	Path     string `json:"path"`
	Key      string `json:"key"`
}

type ImagePlan struct {
	Owner      string            `json:"owner"`
	ID         string            `json:"id"`
	Renderer   string            `json:"renderer"`
	Target     string            `json:"target"`
	Sources    []string          `json:"sources"`
	Provenance []ImageProvenance `json:"provenance"`
	Failure    string            `json:"failure"`
	Action     string            `json:"action"`
	Reason     string            `json:"reason"`
}

type ImageResult struct {
	ImagePlan
	Outcome          string  `json:"outcome"`
	TargetState      string  `json:"target_state"`
	FailureKind      *string `json:"failure_kind"`
	RendererExitCode *int    `json:"renderer_exit_code"`
}
