package preview

import (
	"bytes"
	_ "embed"
	"html/template"
	"mime"
	"net/http"
	"strconv"
	"strings"

	core "github.com/alswl/mind-forge/pkg/services/preview"
)

//go:embed assets/reader.html
var readerTemplate string

//go:embed assets/reader.css
var readerStyle string

var reader = template.Must(template.New("preview").Parse(readerTemplate))

type versionOption struct {
	ID, Label             string
	Selected, Unavailable bool
}

type browserBlock struct {
	Kind, Label  string
	Number       int
	Base, Target template.HTML
}

type browserPage struct {
	Path, Home, Problem                   string
	Requested, HasHistory, EmptyHistory   bool
	Compared, Identical, TargetIsWorktree bool
	Base, Target                          core.Version
	Bases, Targets                        []versionOption
	Blocks                                []browserBlock
	Worktree                              template.HTML
	WorktreeAvailable                     bool
}

func acceptsHTML(header string) bool {
	for item := range strings.SplitSeq(header, ",") {
		media, params, err := mime.ParseMediaType(strings.TrimSpace(item))
		if err != nil || media != "text/html" {
			continue
		}
		if q, ok := params["q"]; ok {
			if weight, err := strconv.ParseFloat(q, 64); err != nil || !(weight > 0 && weight <= 1) {
				continue
			}
		}
		return true
	}
	return false
}

func (api api) browser(w http.ResponseWriter, r *http.Request, resourcePrefix string) {
	page, status := api.browserPage(r, resourcePrefix)
	var body bytes.Buffer
	if err := reader.Execute(&body, page); err != nil {
		fail(w, http.StatusInternalServerError, "preview_failed", "could not render the preview page")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'; form-action 'self'")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(core.BrowserDocument(page.Path+" · Markdown preview", template.HTML(body.String()), template.CSS(readerStyle))))
}

func (api api) browserPage(r *http.Request, resourcePrefix string) (browserPage, int) {
	page := browserPage{Home: api.prefix, Path: api.source.Path, Requested: r.URL.RawQuery != ""}
	versions, discoveryErr := api.source.Versions(r.Context())
	page.HasHistory = len(versions.Commits) > 0
	page.EmptyHistory = discoveryErr == nil && !page.HasHistory
	var base, target string
	if page.HasHistory {
		base, target = versions.Commits[0].ID, versions.Worktree.ID
	}
	status := http.StatusOK
	if page.Requested {
		switch query, err := parseComparisonQuery(r.URL.RawQuery); {
		case err != nil:
			page.Problem, status = err.Error(), http.StatusBadRequest
		case discoveryErr != nil:
			page.Problem, status = discoveryErr.Error(), http.StatusInternalServerError
		default:
			base, target = query.Get("base"), query.Get("target")
			comparison, err := api.source.Compare(r.Context(), base, target, resourcePrefix)
			if err != nil {
				status, _ = sourceProblem(err)
				page.Problem = err.Error()
				if target == core.Worktree {
					page.Problem += " Restore the file or select a committed target, then compare again."
				}
			} else {
				page.setComparison(comparison)
			}
		}
	} else {
		worktree, err := api.source.WorktreeHTML(r.Context(), resourcePrefix)
		if err != nil {
			status, _ = sourceProblem(err)
			page.Problem = err.Error() + " Restore the file and reload, or compare two commits."
		} else {
			page.Worktree, page.WorktreeAvailable = worktree, true
		}
		if discoveryErr != nil && page.Problem == "" {
			status, _ = sourceProblem(discoveryErr)
			page.Problem = discoveryErr.Error() + " Reload to retry loading history."
		}
	}
	page.Bases = options(versions.Commits, base)
	if page.HasHistory {
		page.Targets = options(append([]core.Version{versions.Worktree}, versions.Commits...), target)
	}
	return page, status
}

func options(versions []core.Version, selected string) []versionOption {
	list := make([]versionOption, 0, len(versions)+1)
	found := false
	for _, version := range versions {
		label := version.ID[:min(12, len(version.ID))]
		if version.Kind == core.Worktree {
			label = "Working tree"
		}
		active := version.ID == selected
		list = append(list, versionOption{ID: version.ID, Label: label, Selected: active})
		found = found || active
	}
	if selected != "" && !found {
		list = append(list, versionOption{ID: "", Label: "Unavailable selection", Selected: true, Unavailable: true})
	}
	return list
}

func (page *browserPage) setComparison(comparison core.Comparison) {
	page.Compared, page.Identical = true, comparison.Identical
	page.Base, page.Target = comparison.Base, comparison.Target
	page.TargetIsWorktree = page.Target.Kind == core.Worktree
	for index, block := range comparison.Blocks {
		var label string
		switch block.Kind {
		case "added":
			label = "Added"
		case "deleted":
			label = "Deleted"
		case "modified":
			label = "Modified"
		case "retained":
		default:
			continue
		}
		part := browserBlock{Kind: block.Kind, Label: label, Number: index + 1}
		// Core returns only fragments filtered by the Markdown renderer.
		if block.BaseHTML != nil {
			part.Base = template.HTML(*block.BaseHTML)
		}
		if block.TargetHTML != nil {
			part.Target = template.HTML(*block.TargetHTML)
		}
		page.Blocks = append(page.Blocks, part)
	}
}
