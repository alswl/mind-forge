# HTML output

`mf build` assembles one editable output, removes private content, rebases its
resource paths, and renders Markdown (the default) or HTML. It does not start a
server or publish anything.

```sh
mf build projects/research::brief::design
mf build projects/research::brief::design --format html
mf build projects/research::brief::design --format html --output json
mf build projects/research::brief::design --format html --dry-run
```

The artifact format flag is independent of the global JSON/text envelope flag.
Defaults are `build/brief/design.md` and `build/brief/design.html`; different outputs
retain different paths. `--out` still obeys source-overlap and project build-root
checks. Zero/multiple-output selection follows the existing resolver: multiple
outputs need an explicit identity or configured default. Root and nested projects,
category and bundle layouts, single files and ordered blocks use the same renderer.

HTML supports headings, paragraphs, lists, links, tables, fenced code, local images,
and Mermaid fences. Images use the existing rebased resource paths; assets are not
bundled or copied automatically. The output page needs access to those resources.
Prompt, Thinking and additional content are not included. Private blocks and
callouts are removed before HTML rendering, including from comments and scripts.
An initial private title block remains an error, as in Markdown builds.

## Project template

Configure a project-relative static body template in `mind.yaml`:

```yaml
build:
  html_template: templates/page.html
```

```html
<header class="project-header">Research notes — {{title}}</header>
<main class="mf-content">{{content}}</main>
<footer>Prepared for review</footer>
```

Exactly one `{{content}}` placeholder must be a standalone text node. `{{title}}`
is optional and contains the selected identity/name, escaped as text. The renderer
owns the document head, basic stylesheet, CSP and Mermaid runtime. Template HTML
is safety-filtered; scripts, event handlers, unsafe URLs and active embeds do not
execute. The template is a static body fragment, not a plugin or script interface.
Missing/invalid templates fail before artifact writes; invalid placeholder shape
returns `invalid_html_template`. Dry-run validates the template without creating
files, locks, journals or caches or executing an asset pipeline.

## Mermaid and failure behavior

Mermaid is loaded from the fixed official package URL:
`https://cdn.jsdelivr.net/npm/mermaid@11.12.0/dist/mermaid.esm.min.mjs`.
The browser renders with strict security, disables HTML labels for flowcharts,
and rejects diagram configuration directives/front matter. Raw document HTML is
shown as text; generated Markdown and the substituted template are sanitized.
A CSP also restricts scripts to the built runtime and that Mermaid package version.

Every diagram retains its escaped source in an expandable **Diagram source** block.
Loading failure or a 15-second load timeout displays **Mermaid could not load**.
Invalid syntax or forbidden configuration displays **Mermaid diagram could not be
parsed or uses unsupported configuration**. In both cases the source stays visible;
other content, images and diagrams remain readable. Without JavaScript, the initial
message explains the requirement and the source is already visible.

CDN access is a supported runtime prerequisite. Offline bundles, formula rendering,
footnotes, theme/plugin suites and automatic HTTP hosting are outside this feature.

## Standalone Markdown files

```sh
mf build --file notes.md
mf build --file notes.md --out preview/notes.html --watch
```

`mf build --file` works inside and outside a Mind Repo. It renders a Markdown file
with the built-in HTML template and leaves the source bytes unchanged. By default,
it writes an adjacent file with the same stem and the `.html` extension. Relative
input and explicit output paths are resolved from the working directory. Missing
output directories are created. The command refuses output paths that refer to the
source, including symlink and hard link aliases. An existing output must be a
regular file. Relative links and images continue to reference their original
locations when the output moves.

Use `--file <PATH>` to select standalone mode. A positional selector such as
`mf build notes.md --format html` still selects managed content. Supply exactly
one selector. `--watch` requires `--file`, and `--root`, `--project` and
`--dry-run` apply only to managed builds. File mode defaults to HTML and accepts
an explicit `--format html`. The standalone renderer processes the file directly,
so review its contents before sharing the artifact.

`mf build-file <PATH>` remains available for existing scripts, with the same
output, watch and JSON options.

Watch mode builds immediately, then watches the source's parent directory for
saves, including saves that replace the file. The directory must remain available
while watching. A short debounce merges bursts of save events, and builds run
one at a time. Only successful builds replace the HTML. A failed initial build
or rebuild reports the source and reason on stderr, retains any previous HTML,
and retries on the next save. Resource changes are picked up when the browser
reloads the resource. Refresh the page to see a rebuilt document. Ctrl-C or SIGTERM
stops the watcher cleanly with exit status 0. Watching acquires no Mind Repo lock.

With `--json` or `--output json`, a one-shot success writes a standard result
envelope to stdout with `data.source`, `data.output`, `data.format`, and
`data.size_bytes`. Both paths are absolute and the format is `html`. A one-shot
failure writes an error envelope to stderr and exits nonzero. In watch mode,
each successful build writes one newline-delimited result envelope to stdout.
Each build failure writes one error envelope with kind `build_file_failed` to
stderr, or `usage` for an overlapping path. Watch setup and event-stream errors
use `build_file_watch_failed`. There is no extra result on shutdown.
`--quiet` suppresses successful stdout in both modes and keeps diagnostics.
If the HTML was replaced and a subsequent filesystem sync or cleanup reports a
problem, the command reports a warning on stderr and in JSON `data.warnings`
when it emits the success result.
