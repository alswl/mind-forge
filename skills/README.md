# mind-forge skills

Claude Code skills for driving the `mf` CLI and the mind-forge mind/output
workflow. Each `SKILL.md` is the ground truth for how this repo is meant to be
driven by an agent: the exact command surface, the research/writing protocol,
and how to inspect registered evidence and authored files. Load them by task —
the right one fires automatically when a request matches its `description`.

## At a glance

| Skill | Role |
|---|---|
| [mf](mf/SKILL.md) | Start with one idea or continue one selected Output |
| [mf-plan](mf-plan/SKILL.md) | Check evidence directly, plan or reconsider a draft |
| [mf-write](mf-write/SKILL.md) | Draft, continue, revise or build prose |
| [mf-review](mf-review/SKILL.md) | Review current text and discuss inline or chat feedback |
| [mf-publish](mf-publish/SKILL.md) | Prepare exact bytes, record author approval and verify delivery |
| [mf-cli](mf-cli/SKILL.md) | Resolve identities, locate Sources and use the CLI contracts |

Use any skill directly. Writing and review can repeat on the same Output.
Changed evidence can send a specific passage back to planning for verification.
Private Handoff and Feedback preserve context in editable Markdown across sessions.

## Getting started (5 minutes)

Requires the `mf` binary. To build from source, install Go `1.26.11` and GNU Make:

```bash
git clone https://github.com/alswl/mind-forge.git
cd mind-forge
make build
export PATH="$PWD/bin:$PATH"
```

Make a repo and walk the core workflow:

```bash
mkdir my-repo && cd my-repo
mf init
mf project new notes --layout category
printf '# Reference\n\nA local reference.\n' > reference.md
mf source new ./reference.md --project notes
mf mind new first-note --project notes
mf output new first-note summary --file --project notes
mf mind index --check --project notes
mf build projects/notes::first-note::summary
```

Then ask an agent to take it further — the relevant skill auto-loads. The full
repo-level walkthrough is in [quickstart.md](../quickstart.md) and the product
manual in [docs/manual/cli.md](../docs/manual/cli.md).

## Keeping the skills current

Each skill is a `SKILL.md` that must stay in sync with the CLI surface and the
article workflow — `mf-cli` is the largest and most frequently updated (it is
regenerated against the current `--help` output). When a spec changes command
behavior, update the affected `SKILL.md` as part of the change (see spec 074
for the precedent).

## Behavioral evaluation

The shared [suite](evals/suite.json) preserves the original seven scenarios and
adds mind/output, layout, additional, partial-work and failure cases. The original
per-skill eval files remain historical evidence; their universal Feedback closure
rule is superseded by the current design. See [rubric](evals/rubric.md) for the
current scoring contract. A fixture, lint result or scripted assertion alone is
not a model behavior result.
