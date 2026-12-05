# Export offline reports and reusable SVG

The official v0.7.0 release exports offline chart and table reports. Embedded
WOFF2 fonts and reusable SVG fragments require a source build.

## Build chart and table views

Run these commands from a Mind Repo with a project called `research`. Pick a
renderer from the registry and substitute its exact ID for `RENDERER_ID`.

```sh
mf report renderer list --json
mf report component list --json
mf report init weekly -p research --renderer RENDERER_ID --json
mf report build weekly -p research --view chart --dry-run --json
```

The scaffold lives at `<layout.templates>/reports/weekly` in the project.
Update its sample data and report text. Dry runs inspect the plan without
starting the worker. For actual exports, use Node 24 and run the install command
printed by `report init` from the report directory to install its locked
dependencies. Run the exports from the Mind Repo.

```sh
mf report build weekly -p research --view chart --json
mf report build weekly -p research --view table --json
```

Open the returned artifacts in a browser. Their paths are relative to the
report directory, normally `outputs/report.chart.html` and
`outputs/report.table.html`. Check that the views agree on values, units, and
missing data. You can move the HTML to an empty directory and open it offline.

## Embed a WOFF2 font

On a source build, a custom report can put a valid base64-encoded WOFF2 font
inside the CSS `@font-face` declaration as
`src: url("data:font/woff2;base64,…") format("woff2")`. Use a font you can
redistribute. Relative and remote font URLs fail offline export.

## Export an SVG fragment as a project asset

On a source build, define a named fragment in the report's
`fragments/<name>.yaml`. The [sample manifest](../../examples/report-fragment/fragments/overview.yaml)
shows how to size the canvas and place components.

```sh
mf report fragment build weekly overview -p research --json
```

The command writes `<layout.assets>/reports/weekly/overview.svg` under the
project. Use the returned path to reference it from an Output, with the Markdown
path relative to the source file. Subsequent builds can update the generated
asset. Use [mf-report](../../skills/mf-report/SKILL.md) for an agent-assisted
export or registry extension.
