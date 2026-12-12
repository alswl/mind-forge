package markdown

import (
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/util"
)

// RelativeLinkTarget resolves a Markdown destination against its repository-relative author.
func RelativeLinkTarget(destination []byte, origin string) string {
	decoded := decodeLinkDestination(destination)
	target, err := url.Parse(string(decoded))
	if err != nil || target.Scheme != "" || target.Host != "" || target.Path == "" || strings.HasPrefix(target.Path, "/") {
		return ""
	}
	return path.Join(path.Dir(origin), target.Path)
}

var linkDestinationTokens = regexp.MustCompile(`\\[[:punct:]]|&(?:#[xX][0-9a-fA-F]+|#[0-9]+|[A-Za-z][A-Za-z0-9]*);|[?#]`)

func decodeLinkDestination(destination []byte) []byte {
	return util.ResolveNumericReferences(util.ResolveEntityNames(util.UnescapePunctuations(destination)))
}

// SplitLinkDestination keeps the original Markdown encoding of the query and fragment.
func SplitLinkDestination(destination []byte) (string, string) {
	for _, token := range linkDestinationTokens.FindAllIndex(destination, -1) {
		decoded := string(decodeLinkDestination(destination[token[0]:token[1]]))
		if decoded == "#" || decoded == "?" {
			return string(destination[:token[0]]), string(destination[token[0]:])
		}
	}
	return string(destination), ""
}
