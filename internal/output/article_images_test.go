package output

import (
	"bytes"
	"testing"

	"github.com/alswl/mind-forge/pkg/common/outcome"
	"github.com/stretchr/testify/require"
)

func TestArticleImageFailureRendersOrderedProvenance(t *testing.T) {
	kind, exit := "exit_nonzero", 9
	result := outcome.ImageResult{
		ImagePlan: outcome.ImagePlan{
			Owner: "article:doc.md", ID: "cover", Renderer: "./cover", Target: "assets/cover.png",
			Sources: []string{}, Failure: "required", Action: "render", Reason: "failed_attempt",
			Provenance: []outcome.ImageProvenance{
				{Selector: "watermark", Type: "string", Path: "mind.yaml", Key: "/metadata/watermark"},
				{Selector: "banner.text", Type: "string", Path: "mind.yaml", Key: "/build/banner/text"},
			},
		},
		Outcome: "failed", TargetState: "retained", FailureKind: &kind, RendererExitCode: &exit,
	}
	failure := &Error{Kind: "image_render_failed", Message: "Required article image render failed.", ImageRenders: []outcome.ImageResult{result}}
	var rendered bytes.Buffer
	require.NoError(t, RenderError(&rendered, "text", failure))
	require.Equal(t, "error: Required article image render failed.\n"+
		`Image render owner="article:doc.md" id="cover" renderer="./cover" target="assets/cover.png" sources=[] failure=required action=render reason=failed_attempt outcome=failed target_state=retained failure_kind=exit_nonzero renderer_exit_code=9`+"\n"+
		`  Metadata selector="banner.text" type=string path="mind.yaml" key="/build/banner/text"`+"\n"+
		`  Metadata selector="watermark" type=string path="mind.yaml" key="/metadata/watermark"`+"\n"+
		"\nRun `mf --help` for usage.\n", rendered.String())
	rendered.Reset()
	require.NoError(t, RenderError(&rendered, "json", failure))
	require.Regexp(t, `"selector":"banner.text".*"selector":"watermark"`, rendered.String())
	require.Equal(t, "watermark", result.Provenance[0].Selector)
}
