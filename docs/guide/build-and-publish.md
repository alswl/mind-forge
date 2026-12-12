# Build and publish an output

Select an editable Output with its full identity, such as
`projects/research::brief::summary`. Markdown is the default build format.
For HTML templates and diagram fallback, see [HTML output](build-html.md).
The `first-note` examples below refer to a [legacy Article](legacy-articles.md).


`mf build` merges blocks in filename order and rewrites relative links so they
resolve from the output directory. It can also run an asset pipeline declared
in `mind.yaml`:

```yaml
build:
  strip_first_h1: true
  pipeline:
    - name: d2-to-svg
      input_extension: d2
      output_extension: svg
      command: "d2 {input} {output}"
    - name: svg-to-png
      input_extension: svg
      output_extension: png
      command: "rsvg-convert {input} --output {output}"
```

Only missing or stale outputs are rebuilt, and rebuilding a stage also
rebuilds the stages after it. If an optional tool is missing or fails, `mf`
prints a warning and leaves existing outputs in place. `mf build <article>
--dry-run` prints the plan without running anything.

## Render images from article metadata

Managed image rendering requires a source build.

Declare image renders for a managed Article or Mind Output in the project's
`mind.yaml`. Legacy Article owners use `article:` followed by the indexed
project-relative file or directory path. Mind Outputs use `output:` followed by
the full Output identity, such as `output:projects/research::brief::summary`.

```yaml
build:
  banner:
    text: "Sample notice"
    level: note
  article_images:
    "article:docs/sample.md":
      metadata:
        copyright: "© 2030 Sample Studio"
        tags: [example, graphics]
        watermark: SAMPLE
      renders:
        - id: cover
          select: [banner.text, copyright, tags, watermark]
          sources: [cover.svg]
          target: generated/cover.png
          renderer:
            executable: ./tools/render-cover
            args: [cover]
```

Write the Markdown reference relative to the Article or Output source. The
render target and source assets are relative to the project's configured asset
directory for legacy Articles, `assets/<mind>` for category Outputs, or
`<mind>/assets` for bundle Outputs. Each PNG target has one owner. Conflicts with
authored files, article output destinations, or other producers stop planning.

The renderer runs directly from the project directory with the declared
arguments and an empty environment. Use an absolute executable or a
project-relative `./` path. It reads one JSON document from stdin with
`version: 1`, the selected typed `metadata`, absolute `sources`, and the
temporary `output` path. It must write a valid PNG there and exit successfully.
Child stdout and stderr are discarded. Only selected values are sent.
`banner.text` and `banner.level` come from `build.banner`. The remaining fields
come from the owner record. Tags are an ordered string list.

`mf build <selector> --dry-run --json` includes `data.image_renders` with the
executable identifier, selected-field provenance and action. Preview makes no
renderer calls or filesystem writes. Successful images are reused when the
selected metadata, source bytes, renderer and target bytes still match.

A render defaults to `failure: required`. A failed required render returns an
error and preserves the previous article. Set `failure: optional` to emit the
article with an explicit degraded outcome. An old image may remain at the
stable path, or the target may be missing. The next build retries either case,
even if the previous inputs are restored. Cancellation stops both modes.
Existing extension-based pipeline declarations keep their best-effort behavior.

## Private content

Private content stays in the authored files and is stripped during assembly,
so no build or publish target receives it.

| Marker | Effect |
|---|---|
| `> [!mf-private]` / `> [!mind-forge-private]` callout | The callout is removed (markers inside fenced code are kept as examples) |
| Legacy `<!-- mf-feedback: ... -->` comment | The private annotation is removed |
| Block front matter `mind-forge-visibility: private` | The whole block is skipped |

Each top-level private callout header starts a separate block. Marker syntax
inside a quoted code fence within a private callout stays part of that callout.
A quote after a bare blank line without a new private header is removed as part
of the preceding private callout. The build warns once per affected callout,
giving the source file, the line range from the header through the last removed
quote, and the callout title if present.

> [!IMPORTANT]
> The build fails rather than emit a titleless artifact if the first/title block
> is private, or if `mind-forge-visibility` is anything other than `public` or
> `private`. `mf article lint` reports both cases.

## Publish

```yaml
# projects/notes/mind.yaml
publish:
  default_target: local
  targets:
    - name: local
      type: local
      path: ../../published
```

```bash
mf publish run first-note --project notes --dry-run
mf publish run first-note --project notes
```

| Target type | Behavior |
|---|---|
| `local` | Copies the built article to `path` (relative paths resolve from the project directory; honors `config.prefix`) |
| `yuque-prompt` | Generates a prompt and export for a separate Yuque workflow |

Legacy Article runs may use `publish.default_target` when no target is supplied. File-based publishers in
`.mind-forge/publisher/<name>.yaml` are discovered as well. Front matter is kept
by default; set `publish.strip_front_matter: true` or pass
`--strip-front-matter` for one run (`--keep-front-matter` overrides the
project setting).

`mf render <article> --template report` writes a render prompt instead of a
file. It is meant to be handed to an agent.

## Output paths and local publishing

In category/bundle projects, build products use `build/<mind>/<output>.md|html`.
Local publication preserves the Mind/Output path to avoid same-name collisions.
A destination inside the project must remain under `build/`.
The version confirmation and target approval workflow requires a source build. Confirm a current author-approved version before choosing a target.

```bash
output_id=projects/notes::brief::summary
revision=$(mf output show "$output_id" --revision --json | jq -er .data.revision)
mf publish ready "$output_id" --revision "$revision" --json
mf publish status "$output_id" --json
```

This records the current revision and its default Markdown digest. It writes
only confirmation evidence. A public edit returns the current revision to
Draft, while private-only edits preserve readiness.
If a build setting changes the rendered bytes, status keeps the public
revision confirmation and reports `confirmation_matches_artifact: false`
along with the current artifact digest. Review and approve the changed
payload before delivering it.

Delivery uses the existing default Markdown build. Select an explicit target
and use the exact Output identity. For example, with a configured local target
called `desk`:

```bash
mf build "$output_id" --json
mf publish run "$output_id" --target desk --dry-run --json
```

Read the build file and preview the actual destination and payload digest.
After the author confirms the previewed bytes, use its `revision` and
`payload_sha256` values:

```bash
mf publish ready "$output_id" --target desk --revision "$revision" --payload-sha256 "$payload_sha256" --json
```

After explicit delivery authorization, a target-free confirmation can be
bound to the chosen destination using `--from-confirmation` on the approval
command above. The final target payload must match the confirmed Markdown
digest. Ask the author to approve the exact changed bytes if a channel
transform changes the payload.

To deliver with the matching, scoped approval:

```bash
mf publish run "$output_id" --target desk --revision "$revision" --json
mf publish status "$output_id" --target desk --revision "$revision" --json
```

A changed body, stale build, altered payload, or different destination requires
reconciliation before delivery. A failed receipt write rolls back the
destination when possible. A committed receipt remains evidence of past
delivery after the destination changes. Use `destination_verified` and the
receipt digest to check the bytes currently at that destination. Prompt generation, preview, export and legacy metadata updates
leave verified publication evidence unchanged.
See the [layout reference](../manual/content-layout.md) for selection and path constraints.

## Image sources in local Markdown

Record provenance with `mf asset new FILE --source-url URL --description TEXT`
or update an indexed Asset with `mf asset update PATH --source-url URL`.
Each field is optional. An update preserves omitted values. Use an empty
string to clear one field, such as `--source-url ""`. Use `asset show` or
`asset list --json` to inspect the stored fields. An older CLI can drop
these fields when it rewrites the Asset index section.

Image sources are private to the repository by default. For a built Legacy
Article or category Mind Output, add `--include-image-sources` to a local
Markdown publish preview to inspect a payload that includes sources for
used, indexed Markdown images. Review the exact `data.payload` and its
destination before authorizing delivery. Use the preview's
`data.payload_sha256` for the delivery command.

```bash
mf publish run first-note -p notes --target local --include-image-sources --dry-run --json
# After the author approves the previewed bytes and destination:
mf publish run first-note -p notes --target local --include-image-sources --payload-sha256 "$payload_sha256" --json
```

For a category Output, add `--include-image-sources` to the preview, the
target-scoped `publish ready` with the preview digest, and the authorized
`publish run` with the current revision. The source list can change the
target payload digest while the public revision stays the same. A changed
payload needs explicit approval of those bytes.

The option leaves existing image references in place and creates no image
copies. Bundle Outputs, HTML artifacts, template-origin legacy source files,
and nonlocal targets do not support this option.

## Publication records after legacy article conversion

Converting a legacy article between single-file and directory form moves its
publish records to the converted path, keeping each target, status, URL, and
publication timestamp.

If an earlier conversion left a record at the old path, preview the repair
using the original key and target:

```bash
mf publish update docs/first-note --target local --from-path docs/first-note.md -p notes --dry-run
```

Run the same command without `--dry-run` to move the record in the project
index. This only updates publication metadata. If the old path still belongs
to an indexed article or the destination already has a record for that target,
the command reports a conflict and preserves the existing records.
