# Changelog

All notable changes to this project will be documented in this file.

## [0.9.0] - 2026-12-14

### Features

- Live-preview managed Outputs with `mf serve <output> --watch`. The browser
  refreshes after successful saves and keeps the last successful page and
  assets visible when a build fails (#56).
- Register a Markdown link list as a Source collection. Read citations offline
  and use `mf source verify` or `mf source snapshot` to check or save the
  original pages on demand (#54).
- Inspect YAML front matter per Output source with `mf output show --metadata`
  and check it with `mf output validate`. Managed builds also validate headers,
  and `mf term fix --body-only` preserves them during edits (#58).
- Find article index drift, broken role bindings, and broken links with
  `mf project lint --article-drift`. Use `--update-references` when renaming
  or moving a Legacy Article to update matching inbound links (#47, #48).
- Check asset references and registration integrity with `mf asset check`.
  Asset renames update supported article links (#57).
- Store asset provenance and use `--include-image-sources` to credit images
  in local Markdown publications (#51).

### Fixes

- Use the same Legacy Article selectors for show and update, align article
  index previews with applied identities, and honor explicit Thinking bindings
  in article views and lint (#53, #55).
- Clarify relative project paths and provide copyable recovery commands when
  adding a correction for a missing term (#46, #49).

### Skills and verification

- Preserve Mind-owned Sources across writing handoffs, document the individual
  Output queries, and add evaluation coverage for publication checkpoints
  (#45, #50, #52).

## [0.8.0] - 2026-12-11

### Features
- Export reusable SVG fragments as project assets (#28)
- Expose creative handoff for editable outputs (#29)
- Build standalone Markdown files as HTML (#31)
- Build standalone Markdown with an explicit file selector (#33)
- Serve standalone Markdown previews locally (#39)
- Add self-upgrade for official prebuilt installations (#41)
- Add opt-in Simplified Chinese display (#42)

### Bug Fixes
- Support embedded WOFF2 fonts in offline HTML (#34)
- Route unresolved writing direction to mf-plan

### Documentation
- Map recent Mind Forge workflows by version (#38)

### Miscellaneous
- Complete the Mind Forge authoring lifecycle (#30)

* feat: complete the Mind Forge authoring lifecycle

* fix: confirm an output revision before choosing a target

* fix: recover local delivery when publication receipts fail
- Add browser preview for Markdown history diffs (#32)

* feat(preview): add read-only Markdown history comparison API

* feat(preview): add browser controls for Markdown comparisons

* fix(preview): resolve working tree directory aliases safely
- Fix article index preview and registered paths (#35)

* fix(article): reconcile index preview and persisted registrations

* fix(article): preserve physical paths during index reconciliation

* fix(article): scope refresh collision checks to reconciliation
- Add offline slide deck exports (#36)

* feat(deck): parse authored slide pages

* feat(deck): render scoped static slide fragments

* feat(deck): export offline HTML from the CLI

* feat(deck): add offline navigation and print layout

* fix(deck): preserve export errors and move publication to DAL

* fix(deck): preserve anchors, printable overflow, and valid images
- Render managed article images from selected metadata (#37)

* feat(build): render images from managed article metadata

* fix(build): protect article image planning and recovery

* fix(build): reject article image pipeline drift

## [0.7.0] - 2026-11-28

### Features
- Add the report catalog and local API plus standalone `mf-report`. Both
  binaries embed the engine and export chart and table views as offline HTML.
  Report exports use a caller-provided Node 24 and the project's locked
  dependencies. Release archives and the installer ship both binaries.
- Support lifecycle states and read-only final lint for legacy articles (#20, #25).
- Check explicitly for newer releases with `mf version --check` (#21).
- Let projects suppress configured held-back terminology findings (#23).

### Fixes
- Keep adjacent private callouts and quoted fences private during builds, with
  source locations in diagnostics (#22).

### Documentation
- Prefer single files for short writing deliverables and guide progressive
  planning, drafting, and revision (#24, #26).

## [0.6.3] - 2026-11-23

### Bug Fixes
- Preserve records across article conversion (#16)
- Clarify registration and missing index entries (#17)
- Preserve Typora metadata and directory repairs (#18)

### Documentation
- Explain clean worktree build checks

## [0.6.2] - 2026-11-20

### Fixed
- Tagged release binaries report the release version without the development
  suffix. Prerelease tags keep their suffix, and JSON retains the source commit.

## [0.6.1] - 2026-11-20

### Changed
- Use shared makefile-go modules for build, lint, version preparation and
  release packaging. Initialize the pinned submodule before building from a
  source checkout.
- Use `hack/install.sh` for source and prebuilt installs. The installer keeps
  verifying archive checksums and the candidate version before replacement.
- Use `VERSION` as the single release version source. The shared build
  injects it into the Go binary, so a bump no longer edits Go source.

## [0.6.0] - Unreleased

### Breaking changes
- BREAKING CHANGE: `--config` / `MF_CONFIG` select and validate runtime TOML.
  Select the repository with `--root`, `MF_ROOT`, or cwd instead; author YAML
  remains business data and `config show` retains its business view.
- BREAKING CHANGE: relevant nonempty relative XDG directory overrides now error
  during standard-directory lookup. Unset them or use absolute paths; explicit
  runtime config selection bypasses default config-directory lookup.
- BREAKING CHANGE: pipeline child stdout and stderr now use invocation stderr,
  leaving stdout for results. Redirect stderr for build logs; quiet discards
  ordinary child stdout while retaining child stderr diagnostics.

See [configuration and adoption](docs/guide/configuration.md) for migration steps.

### Added
- Per-invocation Viper runtime settings with CLI > environment > TOML > defaults,
  strict types, explicit false/zero presence and standard user config directories.
- Shared useful help/manual examples and synchronous plain stage feedback for
  real dual-TTY, text, nonquiet sessions; JSON/pipes suppress progress.

### Changed
- Move application queries, preview validation and document persistence to their
  service/DAL boundaries; isolate project selection and process IO per invocation.
- Strengthen production dependency checks for internal packages and exact package
  boundaries. Keep component tests colocated and independent CLI checks external.

### Preserved
- Pipeline best-effort recovery and dependent-stage skipping; author data and
  config show semantics; config export umask, existing mode, symlink and explicit
  output behavior. No atomic-export guarantee or fail-fast behavior is added.

## [0.5.3] - 2026-11-18

### Changed
- Build and install the CLI with Go 1.26.11 and CGO disabled. Source installation
  and manual generation now use Go by default; release archives keep their
  existing platform names and checksum verification.
- Publish the Go implementation as patch version 0.5.3. Text output reports
  the real Go compiler; JSON retains the `rustc` field as
  `not applicable` and adds `compiler`/`go_version`, and platform names remain
  compatible.
- Split commands into per-command Cobra factories under `cmd/mf`, move business
  orchestration into `pkg/services` and enforce package dependency directions.
- Use the pinned shared makefile-go build module, and update agent skills for
  the Go build and current CLI contracts.

### Fixed
- Apply the migration contract corrections recorded as D001–D013: preserve real
  optional Mind paths and schema discriminators; retain sibling conversion
  outputs, registered Source evidence, unrelated project authority and opaque
  term metadata; keep previews read-only while committing explicit refreshes;
  prevent unsafe global term writes; disclose empty glossary registration;
  classify and filter term lint findings; and align help and shell suggestions
  with the published command contract.
- Propagate cancellation through HTTP, file scans, lifecycle work and subprocess
  groups; keep operational slog output on stderr.

### Removed
- Remove the Rust implementation, Cargo toolchain and local CLI/E2E harness.
  Component tests live beside Go code; full CLI and platform acceptance runs in
  the external verification repository.

## [0.5.2] - 2026-11-15

### Removed
- Remove built-in RAG and LanceDB storage, corpus search and maintenance commands,
  embedding configuration, and the `mf-source` skill. Sources use local files and
  `mind-index.yaml`; URL imports and ordinary Source operations remain available.
- Remove Source `--no-index` and `--article` flags and RAG-specific result fields.
  Historical corpus data is not migrated or deleted.

## [0.5.1] - 2026-11-10

### Bug Fixes
- Route legacy article workflows by project layout

### Documentation
- Refine README and add Chinese translation (by @alswl)

## [0.5.0] - 2026-11-10

### Features
- Add output workflows and recoverable content lifecycle (#10) (by @alswl)

### Bug Fixes
- Preserve release workflow contract and asset overwrite policy (by @alswl)

## [0.4.3] - 2026-10-20

### Features
- Let path-form positional arguments select their own project (by @alswl)
- Publish installable tagged release artifacts (by @alswl)

## [0.4.2] - 2026-10-01

### Features
- Skills (by @alswl)

### Bug Fixes
- Disclose quote-protected term corrections and preserve replaced source registrations (spec 081) (by @alswl)
- Derive template-generated article timestamps from file mtime (by @alswl)
- Align CLI selector and publish behavior (by @alswl)
- Identity (by @alswl)
- Name release binaries by target so artifacts do not collide (by @alswl)

### Documentation
- Rewrite README for current CLI surface (by @alswl)

## [0.4.1] - 2026-09-10

### Features
- Add version bump script (scripts/bump.sh) (by @alswl)
- Generate CHANGELOG via git-cliff on bump (by @alswl)

### Bug Fixes
- Trim header from bump changelog preview (by @alswl)

## [0.4.0] - 2026-09-10

### Features
- Boundary-aware linting with standalone mode (spec 044) (by @alswl)
- Add model update commands (by @alswl)
- Safer defaults, single-step authoring, unified `new` verb (spec 046) (by @alswl)
- Show mtime in article list, sort by recency (by @alswl)
- CLI UX consistency audit & refactor (by @alswl)
- Simplify writing workflow (by @alswl)
- Split rename (slug-only) and update --title (by @alswl)
- Add block rename subcommand (by @alswl)
- Align internals with rust-cli.md guide (spec 049) (by @alswl)
- Complete term CLI lifecycle (spec 051) (by @alswl)
- Consolidate correction edits to one path (spec 052) (by @alswl)
- Add --term filter to fix/lint for scoped corrections (spec 053) (by @alswl)
- Add jieba-rs bring-up smoke, LmCorrector heuristic mode, and backfill rules tests (spec 055) (by @alswl)
- Implement LM engine lint with KenLM scoring (spec 056) (by @alswl)
- Thinking skill (by @alswl)
- Improve research and feedback workflow (by @alswl)
- Promote prompts and thinking to first-class schema entities (by @alswl)
- Complete advanced Source RAG implementation (by @alswl)
- Unify repository rag command surface (by @alswl)
- Fix known CLI bugs and add one-step source indexing (spec 069) (by @alswl)
- Generic publish transforms and persistent yuque-prompt file output (by @alswl)
- RAG context enrichment + full-corpus coverage (spec 071) (by @alswl)
- Private content via callouts and block visibility (spec 073) (by @alswl)
- Implement CLI fixes and enhancements (by @alswl)
- Add outline feedback workflow (by @alswl)

### Bug Fixes
- Strip ./ prefix from project paths for consistency (by @alswl)
- Fall back to filesystem mtime when created_at is empty (by @alswl)
- Persist created_at fallback to minds.yaml (by @alswl)
- Update test for TITLE column, remove write-back from read-only list_projects (by @alswl)
- Zero scheme leading byte to stop URL exemption leak (by @alswl)
- Route all-ASCII phrase corrections through ASCII word-boundary path (by @alswl)
- Restore 3-tuple claimed type in scan_file_for_corrections (by @alswl)
- Resolve CLI workflow bugs across build/publish/index/term (spec 059) (by @alswl)
- Resolve known CLI workflow bugs (spec 061) (by @alswl)
- Honest article rm and project index stale pruning (spec 062) (by @alswl)
- Keep substring with boundary-aware modes (spec 063) (by @alswl)
- Resolve build and article workflow bugs (by @alswl)
- Preserve author intent in writing workflow (by @alswl)
- Address user-reported CLI bugs (by @alswl)
- Short-CJK advisory lint, sync --rebuild, actionable collision error (by @alswl)
- Enforce cli contract guardrails (spec 076) (by @alswl)
- Spec 075 — truthful source storage and deterministic term corrections (by @alswl)
- Resolve user-reported CLI bugs (spec 079, #46-#53) (by @alswl)

### Documentation
- Update command examples for new verbs (by @alswl)
- Document rules vs. agent correction model (spec 058) (by @alswl)
- Update (by @alswl)
- Restore product philosophy in readme (by @alswl)
- Promote prompt and thinking as first-class stores (by @alswl)
- Align knowledge store model (by @alswl)
- Document private content (callouts + block visibility, spec 073) (by @alswl)
- Catch mf-cli up to latest CLI surface (#8) (by @alswl)
- Single-envelope guarantee, index order/extras preservation, tie-break disclosure (by @alswl)
- Update (by @alswl)

### Refactoring
- Replace CONTENT column with TITLE in list view (by @alswl)
- Drop the LM engine, keep rules + agent correction (spec 058) (by @alswl)
- Repository-wide structural review and non-breaking refactor (spec 060) (by @alswl)

### Performance
- Compact JSON output and add git short hash to version (by @alswl)
- Cargo aliases and persistent install target-dir (by @alswl)

### Miscellaneous
- Align project ls with article ls format (by @alswl)

## [0.2.1] - 2026-06-18

### Features
- Default article new to directory blocks (by @alswl)
- Add Typora front-matter plugin with config and article injection (by @alswl)
- Add project layout mechanism (by @alswl)
- Add top-level `mf init` repo lifecycle command (by @alswl)
- Review and reorganize CLI command UX (by @alswl)
- Add description and confidence metadata to terms (by @alswl)
- Add unified remove and rename lifecycle operations for all primary objects (by @alswl)
- Elevate --project to global CLI parameter, fix term subcommand scope (by @alswl)
- Path-based entity identity for writing workflow parity (by @alswl)
- Path-centered article list output with content kind labels (by @alswl)
- Unified output infrastructure & flag conventions (spec 039) (by @alswl)
- Article shape conversion (spec 040) (by @alswl)
- Terminal capability detection (spec 041) (by @alswl)
- Wire OSC 8 hyperlink rendering into list/show/verb outputs (by @alswl)
- Tmux (by @alswl)
- Mf article ls auto-matches all projects when run outside a project dir (by @alswl)
- Mispronunciation-aware lint + first-class `term fix` verb (spec 042) (by @alswl)
- Add --delete-* flags, correction attr updates, and project-scoped --misrecognition (by @alswl)

### Bug Fixes
- Strip typora front matter from build output (by @alswl)
- Discover source-kind files during source index (by @alswl)
- Cover article new missing index creation (by @alswl)
- Resolve relative paths to absolute file:// URIs in render_path_link (by @alswl)
- Broaden terminal hyperlink detection and encode file URIs (by @alswl)
- Prevent --fix panic when overlapping corrections match the same text (by @alswl)

### Documentation
- Update (by @alswl)
- Update README and SKILL for publisher→publish target rename (by @alswl)
- No migration (by @alswl)
- No changelog manual (by @alswl)
- Add CHANGELOG.md and git-cliff configuration (by @alswl)
- Regenerate README and SKILL from latest CLI manual (by @alswl)
- Regenerate README and SKILL from latest CLI manual (by @alswl)
- Regenerate README and SKILL from latest CLI manual (by @alswl)
- Regenerate README and SKILL from latest CLI manual (by @alswl)
- Refresh SKILL.md and README after spec 040-042 features (by @alswl)
- Update README and SKILL.md with new term update flags (by @alswl)

### Refactoring
- Rename article storage path fields (by @alswl)
- Remove repo-format, collapse to schema-version only (by @alswl)
- Clean up term lint path handling (by @alswl)

### Testing
- Derive expected --version from CARGO_PKG_VERSION (by @alswl)

### Miscellaneous
- Merge branch '031-layout-mechanism' (by @alswl)
- Add concurrency control, rust-cache, and pin macOS toolchain (by @alswl)

## [0.1.0] - 2026-05-19

### Features
- Add configurable projects_dir to MindsManifest (#2) (by @alswl)
- Complete 014-cli-mind-parity — full CLI parity with mind tool (#3) (by @alswl)
- Add publisher channels and CLI skill, clean up codebase (by @alswl)
- Add publisher e2e tests and CI enforcement (#4) (by @alswl)
- Python mind 0.3.0 YAML compatibility (#017) (by @alswl)
- Implement build banner, article source dirs, and asset layout (#018) (by @alswl)
- Add rename subcommands for project and article (#019) (by @alswl)
- Implement render command with template system (by @alswl)
- Dual-shape terms file support — repo-format detection, read, and write (by @alswl)
- Default article new to blank directory (by @alswl)
- Add version management with draft release workflow (by @alswl)

### Bug Fixes
- Reconcile/clean 数据丢失修复及 P1 代码重构 (by @alswl)
- Upgrade GitHub Actions to use node24 runtime (by @alswl)
- Centralize defaults and honor project paths (by @alswl)
- Remove docs/images/ from project scaffold and lint rules (by @alswl)
- Harden index handling and render prompts (by @alswl)
- Complete index bug handling (by @alswl)
- Implement publish path expansion and generated-article discovery (by @alswl)
- Close BUG-3 and BUG-5 — generated-article publish identity and declared-article index gaps (by @alswl)
- Unify article resolver across index, build, and publish (by @alswl)
- Support global terms via minds-terms.yaml without project context (by @alswl)
- Converge article identity to path全名 and DOCS_DIR relative forms (by @alswl)
- Strip outputs/ prefix in article_output_stem to avoid double path (by @alswl)
- Centralize layout constants, eliminate hardcoded path strings (by @alswl)
- Support schema-tagged repository terms (by @alswl)

### Documentation
- Update SKILL.md with rename subcommands (by @alswl)
- Docs (by @alswl)
- Skill (by @alswl)
- Generate skills and readme (by @alswl)

### Miscellaneous
- Initial commit (by @alswl)
- Implement mf CLI framework (by @alswl)
- . (by @alswl)
- Fix spec compliance and code quality issues

- Fix mf source (no subcommand) exiting 0 — now returns exit code 2 per spec
- Simplify wants_json detection to use windows(2) for --format json pair
- Remove redundant copy/link bool fields from AssetAddPayload (mode suffices) (by @alswl)
- Add GitHub Actions CI workflow

Run build, test, clippy (deny warnings), and rustfmt check on push/PR to master. (by @alswl)
- Implement CLI command skeleton, model types, and CI setup

- Add multi-level command tree: source, asset, project, article, term, build, config, publish
- Add model types for all domains with serde serialization
- Add shared global flags: --config, --verbose, --quiet, --format, --no-color
- Add shell completion generation via `mf completion <shell>`
- Add integration tests with assert_cmd and insta snapshots
- Add GitHub Actions CI workflow with cargo build, test, clippy, fmt
- Set up Cargo.lock for reproducible builds (by @alswl)
- Implement Mind Repo detection and project index command

Adds Mind Repo context detection (upward search for minds.yaml with
50-level limit and symlink safety) and the `mf project index` command
that reconciles the projects list against on-disk mind.yaml entries.
Commands needing repo context now fail fast with a not-in-mind-repo
error envelope outside a Mind Repo, while config/completion/help still
work anywhere.

Refs: specs/003-mind-repo-infra (by @alswl)
- Fix clippy warning: redundant closure in ok_or_else (by @alswl)
- CI build artifacts, cross-compilation, and code review fixes

- Add GitHub Actions artifact builds for Linux x86_64, ARM64, and macOS ARM64
- Add GitHub Release workflow triggered by version tags
- Cross-compile Linux targets via cargo-zigbuild; native macOS build
- Add CommandOutcome::Success variant for proper exit 0 on implemented commands
- Replace hand-rolled iso_now date calculation with chrono crate
- Scoped #[allow(dead_code)] on placeholder-only model modules
- Misc test updates and cleanups (by @alswl)
- Squashed commit of the following:

commit 447c30d4bfcef60ea45b3093f304c1804daae203
Author: Jingchao <alswlx@gmail.com>
Date:   Wed Apr 29 23:23:22 2026 +0800

    Implement mf config business logic, 003 migration, and code review fixes

    - Add service layer (src/service/) with config merge/load/schema/init and
      repo manifest management, strictly separated from cli/ and model/
    - Implement `mf config {schema,show,init}` CLI commands with full error
      envelopes, replacing placeholder stubs
    - Migrate project index business logic from src/runtime/repo.rs to
      src/service/repo.rs (003 tech debt cleanup)
    - Add 14 integration tests in tests/cli_config.rs and 13 E2E tests
    - Add schemars dependency for JSON Schema (Draft-07) derivation
    - Code review: extract shared util module (atomic_write, validate_schema_version),
      remove dead_code allowances, fix --format json double-encoding via
      CommandOutcome::Raw, remove misleading merge _base parameters (by @alswl)
- Implement article core commands and fix code quality

- Full article lifecycle: create (mf article new), list (mf article list),
  build (mf build), index (mf article index), lint (mf article lint)
- Index reconciliation: scan docs/ and sync mind-index.yaml (add/remove)
- Lint with --fix: kebab-case filename validation and auto-rename
- Refactor compute_article_diff to single-pass iteration
- Replace entries.flatten() with explicit error propagation
- Replace String-typed severity/kind with Severity/LintKind enums (by @alswl)
- Implement article core commands: new, list, lint, index, and build

- Add ArticleStatus (Draft/Published) and LintIssue models
- Implement article CRUD: new (with --force overwrite), list, index
- Implement article lint with filename convention checks and --fix rename
- Implement build command reading markdown from docs/
- Extract shared utilities: resolve_project, to_filename, dir_name
- 11 integration tests covering all commands and edge cases
- Replace placeholders for all 5 article/build commands (by @alswl)
- Merge branch '006-article-core' into master (by @alswl)
- Implement project lifecycle commands: new, list, status, lint, and archive

- mf project new <NAME> — scaffold project skeleton, upsert to minds.yaml
- mf project list — list projects with document counts from index files
- mf project status [--project NAME] — per-project status counts
- mf project lint [--project NAME] [--fix] [--rule KIND] — 4 rule checks
- mf project archive <NAME> — placeholder, exits 64
- Add --root <PATH> global flag for repo root override
- Add canonicalize_within path boundary security check
- Add validate_project_name kebab-case validation
- 24 e2e tests covering all commands + boundary cases (by @alswl)
- Implement config-driven build command with index validation

Upgrade `mf build` skeleton to read project config (BuildConfig),
validate article existence in mind-index.yaml (exit 1 if not found),
and write output to config-driven path `{output_dir}/{article}.{format}`.
Add MfError::NotFound variant for article-not-in-index (exit 1). (by @alswl)
- Implement publish MVP: local/yuque-prompt targets and update record

- Add PublishTargetType::YuquePrompt variant for yuque-prompt target type
- Implement mf publish run for local target (atomic copy with dry-run/force)
- Implement mf publish run for yuque-prompt target (stdout prompt + JSON envelope)
- Implement mf publish update with full upsert decision tree
- Add not-implemented guard for yuque/github_pages/custom target types
- Add hint field to NotImplemented error variant for actionable messages
- Add 36 integration tests across all user stories + quickstart E2E test
- Remove publish placeholder assertions; wire real dispatch (by @alswl)
- Implement asset core commands: add, list, update, index

Replace placeholders with four real asset management commands:
- mf asset add: copy/symlink files into project assets/ with SHA-256 hashing
- mf asset list: table/JSON listing with --filter and --type support
- mf asset update: refresh size and hash for single or all assets
- mf asset index: reconcile assets directory with index

Adds sha2 and walkdir dependencies. 39 integration tests + 6 help snapshots. (by @alswl)
- Implement term core commands and cleanup dead code

Features (012-term-core):
- mf term new — create term entries with aliases, tags, definitions
- mf term list — list terms with optional substring filter
- mf term lint — scan docs/ for term consistency with file/block exemptions
- mf term learn — register original↔correct correction pairs
- mf term fix — modify existing terms (alias, tag, definition)

Bad-smell fixes:
- Collapse nested if in find_front_matter_close (clippy)
- Replace match with unwrap_or_default in strip_exempt_regions (clippy)
- Remove unread InternalFinding.term field
- Remove entire Placeholder dead-code path (variant, fn, module)
- Remove unused color module and is-terminal dependency
- Update tests/cli_placeholders.rs assertion tighten (by @alswl)
- Implement structural refactor: directory modules, error model, CLI hygiene

Service layer split into directory modules (term/source/asset/project),
index I/O centralized to service::index, MfError tightened with proper
kind/hint taxonomy, output render consolidated to single dispatch,
repo-context declarative via RepoRequirement, dead code and duplicate
flags removed, main.rs slimmed to 120 lines, success envelope aligned
with charter V (command field), and clig.dev cosmetic fixes applied. (by @alswl)
- Chore (by @alswl)

