package markdown

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Digest identifies exact bytes in the authoring and publication contracts.
func Digest(body string) string {
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body)))
}

// BodyRevision identifies public Markdown before build and target transforms.
// Outer blank lines can be left behind by editing private callouts.
func BodyRevision(body string) string {
	return Digest(strings.Trim(body, "\r\n"))
}
