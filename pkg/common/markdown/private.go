package markdown

import (
	"bytes"
	"strings"
	"unicode"
)

// PrivateCallout identifies an inclusive, one-based range in the original lines.
type PrivateCallout struct {
	StartLine, EndLine int
	Title              string
	Continued          bool
}

// PrivateCallouts finds private ranges without changing the source or its line numbers.
func PrivateCallouts(lines []string) []PrivateCallout {
	var result []PrivateCallout
	var fence FenceTracker
	for i := 0; i < len(lines); {
		line := strings.TrimRight(lines[i], "\r\n")
		inside := fence.processLine(line, true)
		quoted, _ := privateQuote(line)
		title, private := privateHeader(quoted)
		i++
		if inside || !private {
			continue
		}
		callout := PrivateCallout{StartLine: i, Title: title}
		var quotedFence FenceTracker
		for {
			next := i
			for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
				next++
			}
			if next == len(lines) {
				break
			}
			quoted, ok := privateQuote(strings.TrimRight(lines[next], "\r\n"))
			if !ok {
				break
			}
			if !quotedFence.processLine(quoted, true) {
				if _, nextPrivate := privateHeader(quoted); nextPrivate {
					break
				}
			}
			callout.Continued = callout.Continued || next > i
			i = next + 1
		}
		callout.EndLine = i
		result = append(result, callout)
	}
	return result
}

func privateQuote(line string) (string, bool) {
	trimmed := strings.TrimLeftFunc(line, unicode.IsSpace)
	content, quoted := strings.CutPrefix(trimmed, ">")
	if !quoted || len(line)-len(trimmed) > 3 {
		return "", false
	}
	return strings.TrimPrefix(content, " "), true
}

func privateHeader(quoted string) (string, bool) {
	rest, ok := strings.CutPrefix(quoted, "[!")
	if !ok {
		return "", false
	}
	kind, title, ok := strings.Cut(rest, "]")
	if !ok {
		return "", false
	}
	kind = strings.ToLower(kind)
	return strings.TrimSpace(title), strings.HasPrefix(kind, "mf-") || strings.HasPrefix(kind, "mind-forge-")
}

// PrivateContinuation locates a callout split by an unquoted blank line.
type PrivateContinuation struct {
	StartLine, EndLine int
	Title              string
}

// StripPrivateCallouts removes private regions while retaining public Markdown.
func StripPrivateCallouts(content string) (string, []PrivateContinuation) {
	_, body, _, _ := InitialFrontMatter(content)
	prefix := content[:len(content)-len(body)]
	offset := strings.Count(prefix, "\n")
	lines := strings.SplitAfter(body, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var result bytes.Buffer
	result.WriteString(prefix)
	var warnings []PrivateContinuation
	first := 0
	for _, callout := range PrivateCallouts(lines) {
		for _, line := range lines[first : callout.StartLine-1] {
			result.WriteString(line)
		}
		if callout.Continued {
			warnings = append(warnings, PrivateContinuation{StartLine: offset + callout.StartLine, EndLine: offset + callout.EndLine, Title: callout.Title})
		}
		eol := "\n"
		if bytes.HasSuffix(result.Bytes(), []byte("\r\n")) {
			eol = "\r\n"
		}
		for bytes.HasSuffix(result.Bytes(), []byte(eol+eol+eol)) {
			result.Truncate(result.Len() - len(eol))
		}
		first = callout.EndLine
		for first < len(lines) && strings.TrimSpace(lines[first]) == "" {
			first++
		}
		if result.Len() > 0 && !bytes.HasSuffix(result.Bytes(), []byte(eol+eol)) && first < len(lines) {
			result.WriteString(eol)
		}
	}
	for _, line := range lines[first:] {
		result.WriteString(line)
	}
	return result.String(), warnings
}
