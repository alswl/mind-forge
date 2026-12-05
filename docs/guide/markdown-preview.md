# Local Markdown preview and comparison API

Browser preview and Git history comparison require a source build.

## Start and stop

From an ordinary Git working tree, run:

```sh
mf preview docs/notes.md
mf preview docs/notes.md --listen 127.0.0.1:0 --json
```

The path can be absolute or relative to the current directory. It must identify
a regular UTF-8 `.md` or `.markdown` file in that Git worktree at startup.
File extensions are matched case-insensitively. The command accepts an
untracked file and a repository without commits.

The default listener is `127.0.0.1:0`. A port of zero asks the OS to select a
free port. Loopback IPv4 and bracketed loopback IPv6 addresses are accepted.
`localhost` binds to `127.0.0.1`. On success stdout contains one copyable URL
with the effective address, a per-process access key, and a trailing slash.
JSON mode emits `{"status":"ok","command":"mf","data":{"url":"…"}}`.
The URL is emitted in quiet mode too. Keep the access key local.
Press Ctrl-C or send SIGTERM to stop the server and release the listener.
Argument errors use exit status 2. Startup or serving failures use exit status
1 and print a diagnostic on stderr.

## Compare in a browser

Open the printed URL in a browser. The first view shows the current working
tree. Select a **Baseline commit** and a **Target version**, then choose
**Compare**. The target can be another commit or **Working tree**. The menus
show abbreviated commit IDs and the comparison shows full commit IDs.

Added and deleted blocks carry text labels. Modified blocks show **Before**
and **After**. Retained content appears once in reading order. On narrow
screens the two sides of a modification stack in that order.

The comparison URL retains both selections. Reload it or select **Compare**
again after saving a file to read the latest worktree bytes. **Show working
tree** clears the comparison. If the worktree file is removed, restore it and
retry or select a committed target. With no committed versions, the browser
shows the worktree and enables comparison after an eligible commit and reload.

## HTTP v1 contract

Set `PREVIEW_URL` to the full printed URL including its trailing slash. The
paths below are relative to it. Send requests to the exact printed host and
port. All routes accept GET and send `Cache-Control: no-store`.

| Path | Successful response |
| --- | --- |
| Empty path, i.e. the printed URL itself | 200, `text/html`. Rendered current worktree Markdown. Reload to read current on-disk bytes. |
| `api/v1/versions` | 200, JSON with `path`, `commits` and `worktree`. |
| `api/v1/compare?base=ID&target=ID` | 200, JSON with `path`, `base`, `target`, `identical` and `blocks`. |
| `resources/<repository-relative-path>` | 200, current on-disk regular file. Byte ranges may return 206 or 416. |

Browser navigation sends `Accept: text/html` and receives the interactive
HTML reader at the printed URL. That view uses the optional `base` and
`target` query parameters. Browser errors stay in the reader so the user
can adjust their selection. Requests without explicit `text/html` support
retain the plain HTML and JSON error responses at the printed URL. The
`api/v1` routes continue to return JSON regardless of the Accept header.

A version is `{"id":"…","kind":"…"}`. A commit has kind `commit` and its
full Git object ID. The current working tree has ID and kind `worktree`.
`path` is the selected repository-relative path with slash separators.
`commits` lists eligible commits in Git topological order, descendants
before ancestors, including commits that inherit the same file unchanged.
History is limited to commits reachable from local refs (including local
remote-tracking refs) or HEAD. At the selected path the commit must have a
regular Git blob containing UTF-8 Markdown text without NUL bytes.
The list is empty in an unborn repository. The `worktree` selector remains
available when the file is removed after startup.

Comparison requires exactly one `base` and one `target` query value. The base
is a complete reachable commit ID. The target is a complete reachable commit
ID or `worktree`. A new worktree comparison reads actual disk bytes even if
different content was previously staged. Each comparison reads each selected
content snapshot once, reusing it when both endpoints name the same commit.
The response identifies both versions and never substitutes another version
for an unavailable selection.

`blocks` contains top-level Markdown body blocks, including lists, tables,
quotes and fenced code. The renderer resolves links using the full snapshot.
Leading front matter is ignored as in the static build. Alignment matches
identical rendered blocks in reading order. Between matches, unmatched
blocks are paired in order and any remainder becomes additions or
deletions. Each side retains its reading order when the other side's
null fields are ignored.

| `blocks[].kind` | `base_html` | `target_html` |
| --- | --- | --- |
| `retained` | Rendered HTML | Same HTML |
| `modified` | Earlier rendered HTML | Later rendered HTML |
| `deleted` | Rendered HTML that can still be read | `null` |
| `added` | `null` | Rendered HTML |

`identical` is true when the rendered bodies match. Comparing a commit to
itself returns true, with readable retained blocks. An empty body has no
blocks. Rendering-equivalent Markdown edits can have the same result.

API errors use `{"error":{"code":"…","message":"…"}}`.

| HTTP status | Error code | Cause |
| --- | --- | --- |
| 400 | `invalid_request` | Missing, empty, repeated, unknown or malformed comparison query parameters. |
| 400 | `invalid_version` | Unreachable commit, abbreviated ID, ref name, or `worktree` used as the base. |
| 404 | `source_missing` | The worktree file disappeared, or the reachable commit has no regular file at the selected path. |
| 404 | `resource_not_found` | The requested resource is unavailable or the path is outside the resource rules. |
| 404 | `not_found` | Unknown route, host mismatch or missing/incorrect access key. |
| 405 | `method_not_allowed` | A method other than GET was sent to the keyed URL. |
| 422 | `source_unreadable` | Selected content cannot be read as regular UTF-8 Markdown. |
| 422 | `comparison_too_complex` | After common endpoints are trimmed, the alignment matrix would exceed four million cells. |
| 500 | `preview_failed` | Another Git or rendering operation failed. |

Relative Markdown images and links resolve against the selected file's
directory and use the keyed resource route. Resource paths must stay within
the Git worktree and contain no hidden components or symbolic links.
Directories are unavailable. Media types recognized as images, audio or
video can render inline. Other files download as attachments. Historical
versions snapshot the selected Markdown body. Their resource links read
current local files too. The command reads Git objects directly and leaves
HEAD, refs, the index, and working files intact.

## Reproduce with two commits

Use a disposable ordinary Git repository and set `MF` to the absolute path
of the candidate. Create two versions and a staged-plus-edited worktree:

```sh
git init
git config user.name 'Preview QA'
git config user.email 'preview-qa@example.invalid'
printf '# Notes\n\nOld wording.\n\nParagraph to delete.\n\nKeep this anchor.\n\nEnd here.\n' > notes.md
git add notes.md
git commit -m 'Base Markdown'
BASE=$(git rev-parse HEAD)
printf '# Notes\n\nNew wording.\n\nKeep this anchor.\n\nInserted paragraph.\n\nEnd here.\n' > notes.md
git add notes.md
git commit -m 'Target Markdown'
TARGET=$(git rev-parse HEAD)
printf '# Notes\n\nStaged wording.\n' > notes.md
git add notes.md
printf '# Notes\n\nDisk wording.\n\nKeep this anchor.\n\nWorktree insertion.\n\nEnd here.\n' > notes.md
"$MF" preview notes.md
```

Use another shell in the same repository and set `PREVIEW_URL` to the URL
printed by the first shell.

```sh
BASE=$(git rev-parse HEAD^)
TARGET=$(git rev-parse HEAD)
curl -fsS "${PREVIEW_URL}api/v1/versions"
curl -fsS "${PREVIEW_URL}api/v1/compare?base=$BASE&target=$TARGET"
curl -fsS "${PREVIEW_URL}api/v1/compare?base=$BASE&target=worktree"
curl -fsS "${PREVIEW_URL}api/v1/compare?base=$BASE&target=$BASE"
curl -fsS "$PREVIEW_URL"
```

The history comparison includes all four block kinds. The worktree result
contains `Disk wording.`, and the same-commit result has `identical: true`.
Change the worktree file and repeat the request to check reloading.
