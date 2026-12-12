package model

// PublicationEvidence records revision confirmation or target-specific approval and delivery.
type PublicationEvidence struct {
	Identity            string `json:"identity"`
	Revision            string `json:"revision"`
	Target              string `json:"target,omitempty"`
	Destination         string `json:"destination,omitempty"`
	PayloadDigest       string `json:"payload_sha256,omitempty"`
	ArtifactDigest      string `json:"artifact_sha256,omitempty"`
	IncludeImageSources bool   `json:"include_image_sources,omitempty"`
	ApprovedAt          string `json:"approved_at"`
	PublishedAt         string `json:"published_at,omitempty"`
}
