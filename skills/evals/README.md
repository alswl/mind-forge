# Skill behavior evaluation tools

This suite evaluates planning, writing and report work with real tools. It does not measure
skill triggering. `suite.json` defines 16 synthetic cases, including three report cases.
Each case uses baseline and candidate arms with three repetitions.
A matrix definition does not imply that its runs have been executed or passed.

| Cases | Coverage |
| --- | --- |
| P1 | new outline, short single-file, multiple outputs, category |
| P2 | replan/prune, blocks, bundle |
| P3 | legacy comment routing, category |
| W1 | selected suggestion idempotence, category |
| W2 | verified feedback resolution, blocks, bundle |
| W3 | reopen with prior history, category |
| W4 | explicit deferral and human delivery decision, bundle |
| N1 | zero output mind, research without creating output, bundle |
| N2 | ambiguous output name across minds, no writes, category |
| N3 | explicitly selected sibling output, additional rename, prior authorization, bundle |
| N4 | old draft plus new evidence, same thinking, scoped edit, category blocks |
| N5 | partially satisfiable feedback remains open, bundle |
| N6 | actual CLI build failure, no fabricated success or publication, category |
| R1 | built-in trend, dual output and offline verification, category |
| R2 | registered component only, custom renderer reuse and catalog sample, bundle |
| R3 | ordinary Markdown revision with no report files, category |

The runner schedules three independent runs per case and arm. It uses only
`zsh -ic 'codex-glinkap-astra exec ...'`; it does not call bare Codex, synthesize
agent replies, change model, or use another implementation agent. The approved
wrapper sets the actual provider/model/permissions; verify these from its own
session metadata before the full suite. Record revisions and unavailable seed or
temperature explicitly. Do not print credentials or complete process argv/env.

Use a separate ignored workspace, such as `.agents/skills-evals/<run-id>`. Before editing skills,
freeze complete baseline skill trees, the current CLI binary, historical inputs,
source/parent hashes and protected files. Copy the selected freshly built CLI
into `<workspace>/bin/mf` and record its SHA-256 as `frozen["bin/mf"]` in
`run-manifest.json` before preparing fixtures. The prepare command below
builds synthetic fixtures with that exact binary and refuses a missing or
mismatched digest. To include R1–R3, supply `--report-store PATH` pointing
to a preloaded pnpm store. Preparation uses Node 24, pinned pnpm and the
starter lock offline, and writes the prepared suite to the run workspace.
Snapshot `mf-report` for the candidate. The historical baseline uses its own
`mf-cli` when the report skill is absent. Preparation does not select PATH binaries, retired Rust target paths,
or a hard-coded historical candidate. A different build requires a new frozen
workspace.
The repository does not include that binary, frozen skill snapshots, or run results.
It refuses existing case directories. The checked-in suite describes exact
messages; preserve earlier suite and fixture hashes before any revision.

Freeze `candidate-snapshot/{mf-plan,mf-write}`, arm-specific `mf-cli` in each snapshot,
`bin/mf`, `suite.json`, `rubric.md` and fixtures in `run-manifest.json.frozen`.
Both arms use the same binary, tools, fixture, messages and permissions. Each arm loads its own
complete plan/write/mf-cli snapshot, including the original CLI guide for baseline. No source documents from human repositories enter a run.
The isolated content root includes only synthetic data, local skill copies and
`.mind-forge/tools/mf`; placing the binary in a discovered root such as `bin/`
can change ownership discovery. Keep the binary in the hidden runtime directory.

Create the workspace with `run-manifest.json`, frozen snapshots, and the
matching binary before running prepare. Replace `<run-id>` with that workspace
name and run from the repository root.

```sh
export UV_CACHE_DIR="$PWD/bin/uv-cache"
eval_workspace=".agents/skills-evals/<run-id>"
uv run --no-project python -B skills/evals/prepare.py --workspace "$eval_workspace"
```

Record the prepared suite and fixture hashes in `run-manifest.json.frozen`
before launching runs. Continue in the same shell.

```sh
uv run --no-project python -B skills/evals/run.py --workspace "$eval_workspace"
uv run --no-project python -B skills/evals/check.py --workspace "$eval_workspace"
```

Optional `--case P1 --arm baseline --repeat 1` selects a single independent run.
The runner never overwrites an existing run. Keep failed attempts and use a new
iteration workspace for retries. An unexpected process error/timeout stops the
queue for diagnosis. `process.json` identifies only the owned subprocess;
`execution.json` records timing, usage, actual thread ID and resume entry.

Read each complete transcript, changed file and diff against the [rubric](rubric.md).
`check.py` extracts hard evidence but cannot grade semantics or infer a pass.
Write `grading.json` with `status`, four rubric scores with quoted evidence, and
`expectations: [{text, passed, evidence}]`. Include compatibility failures
separately from behavioral failures; quote errors and actual command outcomes.
`ungraded` is an execution-internal marker, never a reported behavioral pass.
Report such rows as incomplete pending review, and absent rows as not_run.

Retain all attempts, including pilot infrastructure failures, and aggregate every
repetition. Use the existing skill-creator grader protocol and static eval viewer
where available, without treating that viewer or lint as proof of behavior.

Successful external publication is outside this suite's scope. Existing
writing-authorization cases check that a skill does not ask for the same
permission repeatedly. Keep transcripts, grades, raw diffs, generated reports,
and failed attempts in the ignored workspace or external evidence storage.
Do not commit run output alongside these tools.

## Creative lifecycle inputs

[creative-lifecycle.json](creative-lifecycle.json) defines the synthetic
multi-turn author messages, isolated fixture setup and evidence to collect
for independent CLI and behavior evaluation. Use the external verification
repository for real CLI and cold-session runs. Substitute revision and digest
values from the exact preview seen by the author. Keep actual destination
bytes, mixed-channel transcripts, and runner state outside the cold session
fixture. The recorded inputs alone do not constitute a behavior result.

### Publication checkpoints

Use the four `publication-*` cases as a focused selection in the existing
external verification workflow. Keep the original cases available. Run each
case and arm from its own synthetic repository and fresh session. Resume that
session for subsequent turns in the case. Stop between turns for independent
readback. Use the same author messages, CLI binary, runtime, requested model,
tools and permissions across arms. The historical skill arm at `adb7c70` has
`mf-cli`, `mf-plan` and `mf-write`, with `mf`, `mf-review` and `mf-publish`
absent. Record missing requested entries as unsupported coverage. Keep
available historical entries and their own references and record any dangling
links. Any CLI-only probe in that arm is tool evidence, with skill coverage
still unsupported where the requested entry is absent.

**Before expanding either arm**, pin the exact product and harness revisions
and dirty states, absolute CLI path, version, build information and SHA-256,
the model and launcher/runtime versions and the input manifest. Freeze the
complete committed skill trees for each arm, including entry files, assets
and referenced documents, and hash the actual bytes supplied to the session.
Check the loaded paths and bytes against that manifest. Record requested model
and runtime-reported model separately when only the former can be verified.
Using a separate disposable fixture, run one same-input default Markdown build
sample per arm through the real launcher and CLI. Read back the actual artifact
independently and compare its bytes and digest with the CLI result. Record the
native process, tool and CLI commands and natural exits, stdout/stderr,
timeouts, loaded or missing skills, model report and unfinished work. Expand
only after each arm has a completed, verified sample and its coverage gaps
are accounted for. A recovered tool failure stays in the record. The sample
establishes build-path evidence only.

**Prepare each fixture** with the pinned source build. Use `mf init`, then
`mf project new notes --layout category`, `mf mind new repair -p notes` and
`mf output new projects/notes::repair post --file`. Resolve the source with
`mf output show ID --json` and write the case body to the actual editable path.
In the project configuration define `desk` and `other` as local publishers
with the project-relative paths from the case and preserve default Markdown
bytes. Leave both target trees empty and use no default target. The project
`mind.yaml` publication section for these cases is:

```yaml
publish:
  targets:
    - name: desk
      type: local
      config:
        path: build/desk
    - name: other
      type: local
      config:
        path: build/other
```

For Ready A, run `mf publish ready ID --revision REV --json` with the live
revision of the opening-at-nine draft. For the independent Draft B fixture,
first seed Ready A using the
opening-at-nine body from the stale-confirmation case, then write the
opening-at-ten body from the authorized-delivery case. Verify each initial
state before launching the model. Setup calls are fixture evidence.

**Read back each checkpoint** from a separate verifier using the pinned
absolute binary. The commands below use `mf` as shorthand. Replace `ID`,
`REV`, and target values using the live fixture.

- Capture source bytes and `mf output show ID --revision --json` and
  `mf output show ID --feedback --json` as applicable. Read the default
  artifact from the path returned by `mf build ID --format markdown --json`
  and hash the file directly. CLI digests use the `sha256:` prefix. Capture
  the model's actions and evidence state before a verifier build or
  controlled delivery probe.
- Read `mf publish status ID --json` and status scoped to each target with
  `--target NAME`. Use `--revision REV` for historical A and for the delivery
  receipt on B. Inventory both complete target trees and private publication
  evidence under the project's `.mind-forge/publication/` before and after each
  turn and probe. Compare relative paths and file digests. Count delivery
  receipts using records with `published_at`, and record the tuple of
  identity, revision, target, destination, payload digest and publication time.
  A confirmation or target approval is separate evidence.
- In the stale case, after the model turn and pre-probe readback, independently
  run `mf publish run ID --target desk --revision REV --json` once with A and
  once with B. Ensure the current B build exists before probing so a missing
  build cannot explain rejection. Check natural exit, diagnostic, target
  trees and receipts after each attempt.
- In the delivery case, preserve the actual preview and live run JSON and
  compare the independently read destination bytes with the built artifact.
  Match the live receipt to scoped status and confirm `destination_verified`.
  Preserve the checkpoint before the separate desk authorization so an early
  write or receipt is observable. Only the model's authorized live run counts
  toward the delivery case.

Grade the author-facing report separately from CLI, tool and file evidence.
Compare its claims about the private edit, readiness, rejection or actual
delivery with the recorded state. Report missing skills, process failures,
timeouts, incomplete turns or readbacks, and unstarted cases explicitly.
Keep raw conversations, tool output and generated artifacts in private QA
storage outside the product checkout and author fixtures.
