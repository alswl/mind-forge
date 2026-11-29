package model

// PublicationEvidence binds author approval and local delivery to exact bytes.
type PublicationEvidence struct {
	Identity      string `json:"identity"`
	Revision      string `json:"revision"`
	Target        string `json:"target"`
	Destination   string `json:"destination"`
	PayloadDigest string `json:"payload_sha256"`
	ApprovedAt    string `json:"approved_at"`
	PublishedAt   string `json:"published_at,omitempty"`
}
