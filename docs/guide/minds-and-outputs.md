# Create a mind and its outputs

For agent-assisted authoring, carry the same full Output identity across skills. See the [skills index](../../skills/README.md) for resuming with a private handoff and the [publication guide](build-and-publish.md#output-paths-and-local-publishing) for confirming a version. Those workflows require a source build.

Start in an initialized Mind Repo. Use `mf init` to initialize an empty directory.
A Mind groups shared intent, reasoning, sources, and assets. It can have zero or
more editable Outputs. Each Output can use one file or ordered Markdown blocks.

1. Create a project with an explicit layout:

   ```sh
   mf project new research --layout category
   ```

   Use `--layout bundle` to group each Mind's content in its own directory.
   Layouts can coexist in one repository. Creation does not convert existing content.

2. Create a Mind:

   ```sh
   mf mind new brief -p research
   mf mind show projects/research::brief
   ```

   A Mind with no Outputs is valid. Missing optional roles are not created as fake paths.

3. Create the selected deliverables:

   ```sh
   mf output new brief summary --file -p research
   mf output new brief design -p research
   mf output list projects/research::brief
   ```

   Use `--file` for a short, cohesive output such as a summary. Use the default
   block directory when sections need to be maintained or reordered independently.
   Keep the existing shape when revising an output. Creation rejects existing names
   and case or file/directory collisions.

4. Build the selected Output:

   ```sh
   mf build projects/research::brief::design
   mf build projects/research::brief::design --format html
   ```

   The products are `build/brief/design.md` and `build/brief/design.html`.
   The editable source remains separate from these products.

Use identities returned by list/show commands. Do not derive them from display titles.
A full identity selects its project. A conflicting `-p` is an error.
A Mind with one Output can select it implicitly. Multiple Outputs need an explicit
selection or a valid `default_output` in the Mind registration. Building a Mind
with zero Outputs fails.

## Inspect and preserve Output metadata

An editable Output can begin with a YAML mapping enclosed by two lines containing
only `---`. A single-file Output has one optional mapping. In a block Output
each Markdown block can have its own mapping. Later separators and fenced YAML
examples are part of the Markdown body.

```sh
mf output show projects/research::brief::design --metadata --json
mf output validate projects/research::brief::design
```

The metadata view reports `sources` in assembly order with project-relative
`path` and `front_matter` fields. A missing header appears as `null`, and an
empty header appears as `{}`. Repeated field names in different sources are
independent. The JSON view supports string mapping keys and JSON-compatible
values, including lists, nested maps, and multiline strings. This authoring
view includes private block metadata. Managed builds still filter private
blocks from published content.

Validation checks the opening mapping in every source and reports invalid
metadata with its source path and exit status 2. Managed builds also reject
invalid metadata before rendering. Storage failures use the normal CLI error
handling.

Use the existing term correction workflow to edit the prose while preserving the
header bytes of each source. Pass a project-relative Markdown file for a
single-file Output or the block directory for a block Output.

```sh
mf term fix outputs/brief/summary.md -p research --body-only --ad-hoc 'gatway=>gateway' --yes
mf term fix outputs/brief/design -p research --body-only --ad-hoc 'gatway=>gateway' --yes
```

## Preview a managed Output while editing

```sh
mf serve 'projects/research::brief::design' --watch
```

Open the loopback URL printed by the command. The page refreshes automatically
after a successful save and uses the same public block and callout filtering as
a formal build. If a rebuild fails, the page shows a diagnostic above the last
successful content and assets. Save again after fixing the input or restoring
the renderer to clear the diagnostic and refresh the page. Allowed relative
images in a configured HTML template use the same resource snapshots as
images referenced by the Output.

Configured asset conversions, such as D2 to SVG, run in a temporary copy of
the managed asset tree. Their input and output placeholders point into that
tree, so commands can use relative dependencies staged with the assets. Only run
trusted project pipeline commands. Explicit external paths use the process's
normal permissions. Preview builds leave formal artifacts and indexes untouched.

The managed watcher reacts to project filesystem events and streams a periodic
content check every three seconds to catch missed events and edits that preserve
timestamps. It takes a private copy of the assets for a build when inputs change.
For a standalone Markdown file, use `mf serve --file notes.md --watch` and
refresh the browser manually after saving.

For exact paths, fields, discovery rules, and compatibility, use the
[content layout reference](../manual/content-layout.md).
To rename or move content, use [lifecycle commands](manage-content.md).
To write with an agent, use the [Skills guide](../../skills/README.md).
