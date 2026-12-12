# Manage sources

Sources preserve evidence and provenance in local files. The project's
`mind-index.yaml` stores registrations, including each Source's name, path,
original URL, tags, and timestamps.

```bash
mf source new ./reference.md --project notes
mf source new https://example.com/reference --name reference --project notes
mf source list --project notes
mf source show sources/file/reference.md --project notes
mf source index --project notes
mf source clean --project notes --dry-run
```

URL imports download and save the original bytes under `sources/web/` or
`sources/rss/`. Local imports copy a file; `--link` creates a symlink and
`--register-only` registers a file already inside the project's sources directory
in `mind-index.yaml` without copying it or creating a semantic index. For
meeting notes, run the preview first and then register the file:

```bash
mf source new sources/meeting/notes.md --register-only --source-kind meeting -p notes --dry-run
mf source new sources/meeting/notes.md --register-only --source-kind meeting -p notes
```

Remove `--no-index` from older archive scripts. Mind Forge removed the flag and
the built-in semantic index in v0.5.2.

Use `list` and `show` to locate evidence, then read the saved file. Search the
repository with your editor or file search tools. Verify factual claims against
Source content and preserve its original URL or path when citing it.

`source index` adopts new files and counts existing sources separately from
registrations whose files are missing. Text output labels the latter
`missing (retained)`. In JSON, the historical `removed` list reports those
same missing files. Their registrations stay in the index. Use `source clean`
or `source remove` for explicit removal. The `source remove --keep-file`
option preserves the file while removing its registration.

`mf source rename <old> <new>` treats `<new>` as a cwd-relative or absolute path.
To rename in place, include its directory and extension, for example:
`mf source rename reference projects/notes/sources/file/renamed.md --project notes`
from the repository root.

Source/Asset ownership and lifecycle moves follow the
[content layout](../manual/content-layout.md) and [lifecycle](manage-content.md)
rules.

## Register a Markdown link collection

Put one linked original and its description on each line. Bare lines and
top-level list items both work.

```markdown
[Issue reproduction](https://example.com/issues/4#reproduction) Steps to reproduce.
- [Review notes](https://example.com/pulls/7) Explanation of the proposed change.
1. [Design overview](https://example.com/docs/design) Background and constraints.
```

```bash
mf source new originals.md --collection --name originals -p notes
mf source list -p notes
mf source show originals -p notes --json
mf project lint -p notes --rule source_collection
```

A collection registers one Source. Open its reported path to read the original
Markdown and cite each URL. Registration, list, show and lint work offline.
Entries start unverified. Ordinary Markdown still imports as a file.

Run `mf source verify originals -p notes [--entry N]` only for reviewed
destinations. It performs anonymous HTTP requests without saving bodies.
Verification describes the response from the page. URLs keep fragments for
citations and distinct entries, and requests omit them. A 401 or 403 retains
the item and reports permission denied. The command reports all attempted
items and exits 1 when any item fails or lacks permission.

Use `mf source snapshot originals -p notes [--entry N]` to explicitly save
original bytes. A failed refresh preserves the previous snapshot. Snapshots
and verification are independent. Both commands support `--dry-run` with no
requests or writes. Collection requests use direct HTTP(S) without credential
helpers, cookies or proxies, and reject cross-origin redirects.

The managed collection directory keeps descriptors and snapshots together.
Source index and clean keep the parent registration and skip its managed
files. Move and rename the parent to move its bundle. Keep original URLs in
citations when the local path changes.

If a registered Output or Article links to a collection descriptor or
snapshot, update the authored link before moving or renaming the collection.
Removing a referenced collection requires `--force` to delete its files.
Use `--keep-file` to remove the registration while keeping its links usable.

If a snapshot is interrupted or reports a cleanup failure, repeat the same
`source snapshot` command. It first checks the committed index and recorded
file identities, then resumes cleanup before making requests. If files or
metadata changed outside Mind Forge and recovery refuses them, preserve the
files and inspect the reported recovery error before retrying.

A collection whose descriptor is missing is reported as missing and retained
by `source index`. `source clean` preserves the collection registration.
When an unregistered file would reuse an existing Source name, the index
reports the conflict and skips the file.

After an interruption during collection registration, rename, or removal,
repeat the original command. Recovery checks the committed index and the
recorded bundle before restoring the previous path or finishing cleanup.
Keep any files reported as changed or unrecognized for inspection.
