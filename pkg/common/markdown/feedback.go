package markdown

import (
	"regexp"
	"strings"
)

var feedbackItem = regexp.MustCompile(`^[-*] \[([ xX])\] (FB-[0-9]+)(?:\s*—\s*|\s*-\s*|:\s*)(.*)$`)
var feedbackComment = regexp.MustCompile(`(?s)<!--[ \t]*mf-feedback\b[ \t]*:?[ \t]*(.*?)-->`)

type FeedbackItem struct {
	ID        string   `json:"id"`
	State     string   `json:"state"`
	Request   string   `json:"request"`
	Replies   []string `json:"replies"`
	StartLine int      `json:"-"`
	EndLine   int      `json:"-"`
	Anchor    string   `json:"-"`
}

// FeedbackItems projects the existing editable checkbox threads.
func FeedbackItems(source string) []FeedbackItem {
	lines, offset := feedbackLines(source)
	var items []FeedbackItem
	for _, callout := range PrivateCallouts(lines) {
		if callout.Title != "Feedback" {
			continue
		}
		first := len(items)
		for i := callout.StartLine; i < callout.EndLine; i++ {
			quoted, ok := privateQuote(lines[i])
			if !ok {
				continue
			}
			line := offset + i + 1
			if match := feedbackItem.FindStringSubmatch(quoted); match != nil {
				state := "open"
				if match[1] != " " {
					state = "resolved"
				}
				items = append(items, FeedbackItem{ID: match[2], State: state, Request: match[3], Replies: []string{}, StartLine: line, EndLine: line})
			} else if len(items) > first && strings.TrimSpace(quoted) != "" {
				item := &items[len(items)-1]
				detail := strings.TrimPrefix(strings.TrimSpace(quoted), "- ")
				if anchor, ok := strings.CutPrefix(detail, "Anchor: "); ok && item.Anchor == "" {
					item.Anchor = anchor
				} else {
					item.Replies = append(item.Replies, detail)
				}
				item.EndLine = line
			}
		}
	}
	// Legacy annotations remain readable before the author migrates them.
	for _, match := range feedbackCommentRanges(source) {
		request := strings.TrimSpace(source[match[2]:match[3]])
		start := strings.Count(source[:match[0]], "\n") + 1
		end := strings.Count(source[:match[1]], "\n") + 1
		items = append(items, FeedbackItem{State: "open", Request: request, Replies: []string{}, StartLine: start, EndLine: end})
	}
	return items
}

// PublicFeedbackLines preserves source line coordinates for exact anchors.
func PublicFeedbackLines(source string) (lines []string, offset int) {
	clean := []byte(source)
	for _, match := range feedbackCommentRanges(source) {
		for i := match[0]; i < match[1]; i++ {
			if clean[i] != '\n' && clean[i] != '\r' {
				clean[i] = 0
			}
		}
	}
	lines, offset = feedbackLines(source)
	cleanLines, _ := feedbackLines(string(clean))
	for _, callout := range PrivateCallouts(lines) {
		for i := callout.StartLine - 1; i < callout.EndLine; i++ {
			cleanLines[i] = ""
		}
	}
	return cleanLines, offset
}

func feedbackLines(source string) ([]string, int) {
	_, body, _, _ := InitialFrontMatter(source)
	return strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n"), strings.Count(source[:len(source)-len(body)], "\n")
}

// StripFeedbackComments removes legacy private comments from Markdown artifacts.
func StripFeedbackComments(source string) string {
	matches := feedbackCommentRanges(source)
	if len(matches) == 0 {
		return source
	}
	var body strings.Builder
	start := 0
	for _, match := range matches {
		left, right := match[0], match[1]
		lineStart := strings.LastIndexByte(source[:left], '\n') + 1
		lineEnd := strings.IndexByte(source[right:], '\n')
		if lineEnd >= 0 {
			lineEnd += right
		} else {
			lineEnd = len(source)
		}
		if lineStart >= start && strings.TrimSpace(source[lineStart:left]) == "" && strings.TrimSpace(source[right:lineEnd]) == "" {
			left, right = lineStart, min(lineEnd+1, len(source))
		}
		body.WriteString(source[start:left])
		start = right
	}
	body.WriteString(source[start:])
	return body.String()
}

func feedbackCommentRanges(source string) [][]int {
	matches := feedbackComment.FindAllStringSubmatchIndex(source, -1)
	if len(matches) == 0 {
		return nil
	}
	_, body, _, _ := InitialFrontMatter(source)
	offset := len(source) - len(body)
	var ranges [][]int
	var fence FenceTracker
	for _, line := range strings.SplitAfter(body, "\n") {
		end := offset + len(line)
		inside := fence.processLine(strings.TrimRight(line, "\r\n"), true)
		for len(matches) > 0 && matches[0][0] < end {
			if !inside && matches[0][0] >= offset {
				ranges = append(ranges, matches[0])
			}
			matches = matches[1:]
		}
		offset = end
	}
	return ranges
}
