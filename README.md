# mind-forge

English · [简体中文](README.zh-CN.md)

[![CI](https://github.com/alswl/mind-forge/actions/workflows/ci.yml/badge.svg)](https://github.com/alswl/mind-forge/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alswl/mind-forge)](https://github.com/alswl/mind-forge/releases)

**A local-first, AI-native CLI for card-based writing and personal knowledge.**

Turn evidence and reasoning into articles, reports, and summaries. `mf` keeps
intent, research, and editable outputs together in a **Mind**, using ordinary
Markdown and YAML files you can edit, version, and reuse.

```mermaid
flowchart LR
  subgraph Mind["Mind · one topic, shared context"]
    direction TB
    Intent["Prompt · goals and constraints"] --> Reason["Thinking · reasoning and decisions"]
    Evidence["Sources and Assets · evidence and media"] --> Reason
    Reason --> Article["Output · article"]
    Reason --> Summary["Output · summary"]
  end
  Article --> Build["Build · exclude private content"]
  Summary --> Build
  Build --> MD[Markdown]
  Build --> HTML[HTML]
  MD --> Publish[Publish]
```

A Mind can begin with research alone and grow into several deliverables. Each
Output is editable as one file or ordered Markdown blocks; Markdown and HTML
builds are derived artifacts. Private content stays in the authored files for direct reading and editing.

## Why mind-forge

| Principle | What it means |
| --- | --- |
| **Diffusion** | Reuse evidence and authored knowledge across outputs; retrieve it with provenance. |
| **Document as Code** | Review Markdown and YAML in Git, lint structure, and build deterministically. |
| **AI Native CLI** | Compose commands with structured JSON, predictable exit codes, and dry-run previews. |
| **Local first** | Keep authored content and source registrations in ordinary repository files. |

## Features

| Capability | What you can do |
| --- | --- |
| **Card-based writing** | Compose an Output from ordered Markdown blocks, or keep it in one file. Develop an article and a summary from the same Mind. |
| **Private authoring, public delivery** | Keep private callouts and blocks alongside drafts; builds remove them while authored files retain them. |
| **Build and publish** | Generate Markdown or HTML, render Mermaid in HTML, customize page templates, and run asset pipelines. Publish built Markdown locally or prepare a Yuque publishing prompt. |
| **Safe organization** | Preview layout conversions, moves, and renames; maintain supported references and recover interrupted changes. [Storage constraints](docs/guide/manage-content.md) apply. |
| **Consistent terminology** | Maintain a shared glossary, lint usage, and apply corrections while respecting quoted and verbatim text by default. |
| **Agent-assisted writing** | Resume, review, and revise the same Output, then confirm its version for publication (source build). |

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/alswl/mind-forge/master/hack/install.sh | sh
export PATH="${MF_INSTALL_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}:$PATH"
```

Prebuilt releases support macOS and Linux on x86_64 and ARM64; the installer
verifies SHA-256 checksums. See [installation](docs/guide/install.md) for version
selection and source builds. Source builds use Go `1.26.11`; from a checkout, run `hack/install.sh`.
See [development checks and external acceptance](docs/dev/build-workflow.md)
for the component-unit and CLI verification boundaries.

## New in the v0.8.0 source tree

The examples below use the v0.8.0 CLI. If you have v0.7.0, follow the [source build instructions](docs/guide/install.md#build-from-source) to try them.

| Task | Try it |
| --- | --- |
| Preview a standalone Markdown file | Run `mf serve --file notes.md --watch` from the directory containing your file. Open the local URL it prints. Each save rebuilds the page. Refresh the browser to see your changes. [Local HTML preview](docs/guide/build-html.md#local-html-preview) |
| Review changes to a draft in Git | Run `mf preview notes.md` in a Git working tree. In the browser, compare a baseline commit with another commit or the working copy. [Markdown history](docs/guide/markdown-preview.md) |
| Use Simplified Chinese in the terminal | Try `mf --lang zh-CN --help`, or set `MF_LANG=zh-CN` for future commands. Translations include Mind and term help, table headings, and selected errors. [CLI language](docs/guide/cli-language.md) |
| Upgrade an official prebuilt installation | Use `mf version --check` to check for updates. On a prebuilt version that includes `mf upgrade`, run it to install the latest stable release. [Upgrade instructions for current and older versions](docs/guide/install.md#upgrade-an-official-installation) |

## Quick start

These commands work on the official v0.7.0 release.

Create a Mind with two editable Outputs, then build an article:

```bash
mkdir my-repo && cd my-repo
mf init
mf project new research --layout category
mf mind new brief -p research
mf output new brief design -p research
mf output new brief summary --file -p research
```

Your editable files stay separate from generated artifacts:

```text
projects/research/
├── outputs/brief/
│   ├── design/01-opening.md   # editable blocks
│   └── summary.md            # editable single file
└── build/brief/              # generated by mf build
    ├── design.md
    └── design.html
```

Edit `design/01-opening.md`, add more numbered blocks as needed, then build:

```bash
mf build projects/research::brief::design
mf build projects/research::brief::design --format html
```

The results are `projects/research/build/brief/design.md` and `design.html`.
Use `--layout bundle` to keep each Mind's files together instead of grouping
by role. See [Minds and Outputs](docs/guide/minds-and-outputs.md) for the full flow.

Builds exclude private content. Publishing is an explicit step that uses an
existing Markdown build. See [build and publish](docs/guide/build-and-publish.md)
for private markers and target configuration.

## Write with an agent

The full workflow requires a source build. Use [`mf`](skills/mf/SKILL.md) to start with an idea or resume a draft. Use `mf-plan` to check evidence and plan, `mf-write` to draft and revise, and `mf-review` to read and discuss feedback. Carry the same full Output identity across skills, such as `projects/research::brief::design`. In a new session, recover the private handoff with `mf output show ID --handoff --json`.

Use `mf-publish` to record the author's confirmation of the current version. Delivery requires an explicit target and publication authorization. See the [skills index](skills/README.md) and the [build and publish guide](docs/guide/build-and-publish.md).

## Documentation

| Task | Guide |
| --- | --- |
| Create and organize content | [Minds and Outputs](docs/guide/minds-and-outputs.md) · [Move, rename, and recover](docs/guide/manage-content.md) |
| Find and reuse knowledge | [Sources](docs/guide/sources.md) · [Terms](docs/guide/terms.md) |
| Produce deliverables | [Build and publish](docs/guide/build-and-publish.md) · [HTML and diagrams](docs/guide/build-html.md) |
| Build standalone Markdown or watch for saves | [Standalone Markdown](docs/guide/build-html.md#standalone-markdown-files) (source build) |
| Compare Markdown revisions in Git | [Browser preview](docs/guide/markdown-preview.md) (source build) |
| Export offline reports and reusable SVG | [Reports](docs/guide/reports.md) (reports in v0.7.0, WOFF2 and SVG assets require a source build) |
| Export offline presentations | [Slide decks](docs/guide/build-html.md#offline-slide-decks) (source build) |
| Render managed images from metadata | [Image rendering](docs/guide/build-and-publish.md#render-images-from-article-metadata) (source build) |
| Look up exact behavior | [CLI reference](docs/manual/README.md) · [Content layouts](docs/manual/content-layout.md) |
| Develop mind-forge | [Build and test](docs/dev/build-workflow.md) |

[All documentation](docs/README.md) · `mf <command> --help`
