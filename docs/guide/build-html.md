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

Standalone build and watch require a source build. The official v0.7.0 release supports managed builds.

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
an explicit `--format html`. Standalone builds filter `[!mf-private]` callouts
from the HTML, including watch rebuilds and `mf build-file`.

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

## Local HTML preview

```sh
mf serve --file notes.md
mf serve --file notes.md --watch
mf serve --file notes.md --watch --include-private
```

`mf serve` accepts a standalone `.md` or `.markdown` file inside or outside a
Mind Repo. It prints a session URL on `127.0.0.1` after the first successful
HTML build. Open that URL in your browser. Serve uses the built-in HTML template
and keeps the page in memory.

With `--watch`, saving the source rebuilds the page. Refresh the same URL
manually to see the latest successful build. A failed build reports the reason
on stderr and keeps the last successful page available. If the initial build
fails, the watcher waits for a successful save before printing the URL. Press
Ctrl-C to stop the server and watcher.

By default, the page filters `[!mf-private]` callouts. `--include-private`
shows them and labels the page **Private Content review mode**. The flag
applies to the current Serve invocation only. Serve leaves the source untouched
and writes no HTML file.

The server provides the page and regular local files explicitly referenced by
its relative links or images, including parent-relative paths. It skips
symbolic links in resource paths and blocks the Markdown source and directory
listings. Linked local files other than images, audio and video are offered as
downloads. The URL works only on the machine running Serve.

With `--json`, the command prints the startup URL and private mode in
`data.url` and `data.include_private`. The startup URL is also available
with `--quiet`. Use `mf preview` to compare Markdown Git versions.

## Offline slide decks

Deck export requires a source build.

`mf deck build <OUTPUT> --out <FILE> [--page <ID>]` builds a managed Mind
Output as a self-contained HTML slide deck. The build uses the report worker
embedded in `mf` and requires Node 24 on `PATH`. The exported file opens
directly in a browser from the filesystem.

Start each page with a top-level `mf-slide` fenced block. Its JSON object
supplies a stable lowercase ID and a non-empty title.

~~~~markdown
```mf-slide
{"id":"overview","title":"Overview"}
```
This quarter's deliveries are ready for review.
~~~~

Use `mf-html` for static HTML or SVG and `mf-css` for page-scoped styles.
Relative image paths resolve from the source file containing the reference.
Decks support local PNG, JPEG, WebP, and a static SVG subset. External
resources, embedded fonts, executable markup, and unsafe CSS are rejected.
Local bitmap files must decode successfully and fit within 16,777,216 pixels.

An `mf-render` fence calls a named renderer registered in the project
`mind.yaml`. To use the built-in bar chart, register a name such as
`quarter-bars` under `deck.renderers` with the value
`builtin/bar-chart-v1`. Bind `series` to a JSON file under `data/`
containing an array of `{"label":"Q1","value":4}` rows. The optional
`mark` binds a file in the configured project asset directory. The optional
`caption` binds the public text of a managed Mind Output.

```sh
mf deck build annual::slides -p minds --out build/decks/annual.html
mf deck build annual::slides -p minds --page overview --out build/decks/overview.html
```

The commands above run from the selected project directory. An explicit
destination must be an `.html` file under that project's `build/decks/`.
Relative destinations are interpreted from the working directory. A single-page
build still validates all page declarations. A failed build preserves any
previous destination file.

Open the exported file and choose a page from the contents list. Left and
Right move between pages, and Home and End jump to the first or last page.
Browser Back and Forward restore the page from the address bar. Share or
bookmark a direct page link such as `annual.html#overview`. When a page ID
cannot be found, the contents list lets you select an available page.

The single-page file uses the same page content and styles. Its direct link
uses the same ID. With JavaScript disabled, the pages remain readable in
order and the contents links jump to their headings.

Print from the browser with headers and footers disabled. The export requests
landscape paper and starts each logical slide on a new sheet. A long slide
continues on additional sheets. The contents and navigation controls are
omitted from print, and a single-page export prints only its selected slide.
