package content

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alswl/mind-forge/pkg/common/markdown"
	"github.com/alswl/mind-forge/pkg/common/model"
	"github.com/alswl/mind-forge/pkg/dal/store"
)

type FeedbackAnchor struct {
	Text      string            `json:"text"`
	Status    string            `json:"status"`
	Locations []HandoffLocation `json:"locations"`
}

type FeedbackThread struct {
	markdown.FeedbackItem
	Location HandoffLocation `json:"location"`
	Anchor   FeedbackAnchor  `json:"anchor"`
}

type FeedbackView struct {
	Status      string           `json:"status"`
	Threads     []FeedbackThread `json:"threads"`
	Diagnostics []string         `json:"diagnostics"`
}

type OutputFeedbackView struct {
	model.Output
	EditablePath string       `json:"editable_path"`
	Feedback     FeedbackView `json:"feedback"`
}

type publicFeedbackSource struct {
	path   string
	lines  []string
	offset int
}

func ReadOutputFeedback(ctx context.Context, project string, item model.Output) (OutputFeedbackView, error) {
	path, err := CheckedPath(project, item.Path)
	if err != nil {
		return OutputFeedbackView{}, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return OutputFeedbackView{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return OutputFeedbackView{}, err
	}
	files, err := store.MarkdownSourceFiles(ctx, path, info.IsDir())
	if err != nil {
		return OutputFeedbackView{}, err
	}
	view := FeedbackView{Status: "missing", Threads: []FeedbackThread{}, Diagnostics: []string{}}
	var sources []publicFeedbackSource
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return OutputFeedbackView{}, err
		}
		body, err := readAuthoredMarkdown(file, "feedback")
		if err != nil {
			return OutputFeedbackView{}, err
		}
		visibility, err := markdown.BlockVisibility(body)
		if err != nil {
			return OutputFeedbackView{}, err
		}
		if visibility != "private" {
			lines, offset := markdown.PublicFeedbackLines(body)
			sources = append(sources, publicFeedbackSource{file, lines, offset})
		}
		items := markdown.FeedbackItems(body)
		slices.SortStableFunc(items, func(a, b markdown.FeedbackItem) int { return a.StartLine - b.StartLine })
		for _, thread := range items {
			view.Threads = append(view.Threads, FeedbackThread{
				FeedbackItem: thread,
				Location:     HandoffLocation{file, thread.StartLine, thread.EndLine},
			})
		}
	}
	if len(view.Threads) != 0 {
		view.Status = "found"
	}
	ids := map[string]int{}
	for i := range view.Threads {
		thread := &view.Threads[i]
		thread.Anchor = locateFeedbackAnchor(thread.FeedbackItem.Anchor, sources)
		if thread.ID == "" {
			continue
		}
		ids[thread.ID]++
		if ids[thread.ID] == 2 {
			view.Status = "ambiguous"
			view.Diagnostics = append(view.Diagnostics, "duplicate feedback ID "+thread.ID+"; compare the thread locations")
		}
	}
	return OutputFeedbackView{Output: item, EditablePath: path, Feedback: view}, nil
}

func locateFeedbackAnchor(text string, sources []publicFeedbackSource) FeedbackAnchor {
	result := FeedbackAnchor{Text: text, Status: "unrecorded", Locations: []HandoffLocation{}}
	if text == "" {
		return result
	}
	for _, source := range sources {
		for i, line := range source.lines {
			for range strings.Count(line, text) {
				at := source.offset + i + 1
				result.Locations = append(result.Locations, HandoffLocation{source.path, at, at})
			}
		}
	}
	switch len(result.Locations) {
	case 0:
		result.Status = "missing"
	case 1:
		result.Status = "exact"
	default:
		result.Status = "ambiguous"
	}
	return result
}
