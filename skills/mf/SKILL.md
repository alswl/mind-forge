---
name: mf
description: Work on a Mind Forge draft from one idea, saved material, an existing draft, or author feedback. Use for a first draft, to continue across sessions, or to move between checking evidence, planning, writing, reviewing, confirming, and publishing one selected Output.
---

# Work on a Mind Forge draft

An idea and a requested form are enough for a short trial draft. Give the
author usable text on the first turn when the direction is clear. A chat draft
can remain in chat. When the author requests workspace changes, use the
supported CLI creation commands and edit the selected source. Keep the
author's voice and leave direction and publication decisions with the author.

The handoff and version-confirmation commands require a source build. Check the
available flags with `mf output show --help` before resuming through the CLI.

When continuing saved work, resolve the project, Mind and exact Output identity
with the commands in [mf-cli](../mf-cli/SKILL.md). Read the editable source and
its `--handoff` and `--feedback` projections. Read any cited source that
could change the next action. Reconcile the recovered state with the latest
request and stay on the same Output. If multiple Outputs remain plausible,
ask which one before editing. In legacy projects, use the Article selector
and its existing authored records.

Choose the action that addresses the current request. Each skill can also be
invoked directly.

- Check a claim, investigate changed evidence, or reshape an outline with
  [mf-plan](../mf-plan/SKILL.md).
- Draft, continue, or revise prose with [mf-write](../mf-write/SKILL.md).
- Read the current text or discuss inline or chat feedback with
  [mf-review](../mf-review/SKILL.md).
- Record a clear confirmation of the current version in the same turn, even
  before a target is named, or execute explicitly authorized publication with [mf-publish](../mf-publish/SKILL.md).

Return the draft, judgment, feedback, or other requested result during this
turn. If work remains, give one next action tied to a specific passage, changed
evidence, or a missing fact. Save material decisions, evidence, open items and
the next step in the existing private Handoff when a saved Output must survive
another session. Keep Feedback threads in their own Markdown callouts.
