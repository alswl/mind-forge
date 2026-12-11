---
name: mf-write
metadata:
  version: 0.3.0
description: Develop a legacy article or a selected output of a mind into detailed prose using its framework, selected private suggestions, Word-style feedback threads, prompt, sources, and thinking ledger; resolve verified feedback with [x]. Use for drafting, editorial revision, feedback incorporation, assembly or build; use mf-plan when the primary work is research, comparison, user choice, or changing goals, criteria, and structure.
---

# Draft and revise a mind-forge article

Own drafting, revision, expression and assembly. Use an existing framework when available. When the author authorizes trial prose and the intent and evidence support it, start with a small draft even if the overall outline is still open. Use the same prompt, evidence, reasoning, and feedback across writing and planning.

## Deliver data reports

When the author requests a data report, pass approved narrative and
deliverable data to `$mf-report`. Use its verified artifact paths in the
handoff. Use the Markdown build for ordinary editable Outputs.

## Resolve the project mode and writing target

1. Locate the Mind Repo (`minds.yaml`) and the requested project with `mf project list --json`; use the selected entry's repo-relative `path` for `mf project show <project-path> --json` and subsequent project scope. Require a successful `project show`, then read that project's actual `mind.yaml` before invoking `mf mind` or `mf output`. Route each project independently, including projects sharing one repo: absent `content_layout` uses legacy Article; explicit `category` or `bundle` uses Mind/Output. An unreadable or invalid configuration (including an invalid layout value) is an error to report, not a reason to fall back or migrate. Read the file itself for routing; `mf config show` can return defaults after a load error and is not proof that the project configuration is valid. Use `$mf-cli` for exact flags.
2. Resolve the target using the matching column below. Preserve CLI-returned identities, paths, shape and bindings; never infer ownership from a title, basename, or a directory named `outputs`. If the request is ambiguous, show the CLI candidates and ask; never select the first match. For preliminary research without a requested deliverable, create no article, output or workflow files merely to satisfy the skill. For new work, prefer one Markdown file for a short, cohesive deliverable such as a weekly to-do list or brief note. Choose blocks when sections need to be maintained or reordered independently. Keep the shape of an existing target when revising its content.

Before creating a Mind/Output deliverable, reuse the resolved Mind or create it with `mf mind new <mind> -p <project>` if it is missing.

| Operation | Legacy: no `content_layout` | Mind/Output: `category` or `bundle` |
|---|---|---|
| Locate and read | `mf article list -p <project> --json`, then `mf article show <article-selector> -p <project> --json` | `mf mind list/show --json`, then `mf output list/show --json`; read the selected output's handoff with `mf output show <output-identity> --handoff --json` |
| New short, cohesive deliverable | `mf article new <title> --file -p <project> --json` | `mf output new <mind> <name> --file -p <project> --json` |
| New deliverable with independently maintained sections | `mf article new <title> -p <project> --json` | `mf output new <mind> <name> -p <project> --json` |
| Reconcile after edits | `mf article index -p <project> --json`, then `mf article lint -p <project> --json` (Article index has no `--check`) | `mf mind index -p <project> --json`, then `mf mind index --check -p <project> --json` |
| Build | `mf build <article-selector> -p <project> ...` | `mf build <output-identity> ...` |

For a newly created legacy article, read `data.details.path`, refresh `article list`, and use the listed identity for that path in `article show`. Directory create responses may include a trailing `/`. After `mf output new`, read back the created output identity and path.

3. In legacy mode, read existing `prompt` and `thinking` bindings returned by `article show`; use their returned paths and binding status. Stop on conflicting/duplicate bindings; do not repair or rebind an orphan by guessing. In Mind/Output mode, read `project_identity`, `mind_identity`, `output_identity` and the existing mind `roles` (prompt, thinking, sources, assets and applicable constitution). Role paths are project-relative; `mind show` returns existing roles only. Discover extra resources with `mf additional list/show` in Mind/Output mode; presence does not establish feedback status. A mind owns zero to many outputs and one intent/reasoning workspace. Choose one requested output or an unambiguous configured default before editing; do not duplicate a shared prompt for sibling outputs.
4. Prompt and Thinking are optional in both modes. Read and maintain existing bound files and any applicable constitution; do not create missing stores or block writing because they are absent. Use explicit user intent, authored prose, selected Suggestions, Feedback and verified evidence. Throughout the steps below, instructions to read/update Prompt or Thinking apply only when that resource exists. Keep necessary working decisions or open questions in local `mf-private` regions of the resolved source, or in conversation during preliminary research; missing stores are not completion prerequisites. Explicit requests to author a new resource require a verified location and binding, not a path synthesized from the target basename.
5. In legacy projects, editable source is the configured article path (often `docs/`), while `outputs/` is usually generated. In category/bundle projects, `outputs/` can contain editable sources, and `build/` contains generated artifacts. In both modes, configuration and CLI-returned source/artifact paths decide; never edit a generated draft as source or overwrite source during build. Dry-run `path: null` is not a created file.
6. Retain the selected mode and selector for indexing, build, publishing and metadata updates throughout this workflow. Do not add `content_layout`, move files, convert shapes, or migrate a project as a compatibility repair: setting the field disables the legacy Article entry without converting existing articles. For separately authorized lifecycle changes, use the mode's CLI, preview then apply, and read back identities, paths and bindings. Do not hand-edit indexes or simulate CLI operations. A structural check does not establish editorial completion.

Read the selected output, relevant sources and terms, existing prompt/thinking, all Suggestions and Feedback, and source provenance before editing. For Mind/Output evidence, use [Preserve evidence for a Mind](../mf-cli/SKILL.md#preserve-evidence-for-a-mind). For Legacy Articles use project Source commands and file search. Read the saved files and report any missing evidence.

In the rest of this skill, “selected output” also means the resolved legacy article source. Prompt/Thinking references remain conditional on existing bindings; they never require backfilling files.

## Resume and save the selected Output

For category or bundle, resolve the exact Output and run `mf output show <output-identity> --handoff --json` and `mf output show <output-identity> --feedback --json` before editing. Use the returned `editable_path` and `handoff.locations` to review the authored Markdown alongside the decision, rework and evidence, open items and next step. In a fresh session, report what you recovered and the next action before revising. With `missing` or an older CLI that lacks the flag, read the existing private notes and bound roles and report any gap. For `invalid` or `ambiguous`, report the diagnostics and locations and resolve the record only when its authority and the authorized edit are clear.

During an authorized creative turn, update the one `Handoff` callout in the selected editable Markdown file or its existing author block when saving a writing checkpoint, changing a material decision or returning to `$mf-plan`. Use the four fields in `$mf-cli`. Keep the current decision, still-relevant reasons for rework and their evidence references, open items and next step. Re-query the same identity to verify the saved record. Existing author intent, Sources, Thinking, Suggestions and Feedback retain their own roles. Leave Legacy Article handoff on its existing path.

## Draft or revise

- Select only the requested files and scope; otherwise continue empty, stub, or explicitly targeted sections.
- Reconcile recovered work with the latest instruction. Carry forward only explicit author authorization that applies to this output and scope. For a Legacy Article, recover from its private plan or existing Thinking keyed to the exact CLI identity.
- Before drafting or expanding prose, including a first request and Legacy Articles, check whether the outline, author intent and available evidence give enough direction for the requested scope. If a missing decision or fact would change the direction or comparison, pause the affected prose. In the author-facing reply, explicitly suggest using `$mf-plan`, say what it should resolve and explain how that would affect the draft. Leave the choice with the author.
- When handing an authorized Mind/Output turn back to planning, also save the `$mf-plan` next step in the same private Handoff and verify it on readback. Keep Legacy Article handoff on its existing path.
- When continuing a planned revision, also recover each affected section's task, source locator, completion condition and author choices from the linked Thinking or private plan on this Output. Use them to check that the plan and evidence still support the authorized change.
- Proceed where the available intent and evidence support the requested work. An unfinished outline, unrelated empty sections, incomplete materials, or a missing Handoff can coexist with a clear local revision or a short trial draft.
- Start with a useful, reviewable draft of the authorized section when the author provides a workable idea, existing prose, or actionable feedback. A short draft can be delivered in chat on the first turn from one idea. A full plan, saved task state, and closure of unrelated feedback are optional. Place author-supplied prose verbatim in the agreed context and preserve the surrounding heading hierarchy. Leave deferred sections as they are. Use feedback and verified new material to revise the draft in later passes, and report the next unresolved choice only if it affects the work the author wants to do next.
- Treat the existing heading hierarchy as the writing contract. Expand it section by section; if the overall structure must change, record the reason and hand the structural decision back to `$mf-plan`.
- Read private regions titled `Suggestions` and `Feedback` as workflow input. In `Suggestions`, ensure `[x]` items are reflected in the prose and leave `[ ]` items dormant unless the user explicitly overrides the selection. A checked suggestion remains selected after drafting; on later runs, verify or refine its existing realization instead of inserting it again. Generic `mf-private` notes outside these titled regions remain context, not automatic instructions.
- Do not fill every heading from general model knowledge. Use the prompt, selected suggestions, explicit feedback, authored prose, and verified sources. When these do not establish a required judgment, leave the framework intact and ask for the missing choice instead of inventing a position.
- Edit subtractively. Delete repetition, throat-clearing, duplicated examples, stale branches, and passages that no longer serve the article's intent; prefer clean removal over rewriting material that has no job. Preserve substantive authored content, and surface broad or judgment-changing deletions before applying them.
- Preserve substantive prose. Surface thesis or factual-judgment changes instead of silently replacing them.
- Apply intent, evidence, terminology, and constitution rules without forcing prose through an obsolete outline.
- Cite factual claims with the verified source path and a locator when useful, such as a transcript timestamp.
- Honor limited-scope requests strictly. Track remaining work as open loops rather than expanding the requested deliverable.
- Write in the author's established voice, not a generic one. Prefer phrasing from the author's drafts, prior writing, and feedback over paraphrase; use external sources as evidence, paraphrase them appropriately, and cite them. Keep bridging prose in the same register as the surrounding authored text.
- Divide labor: supply structure, connective prose, and evidence placement, but leave the thesis, judgment calls, and signature lines to the author. Never manufacture the author's stance or conclusions; infer them only from the prompt, the author's prose, or explicit feedback. Where these do not establish a needed judgment, leave a marked placeholder for the author instead of adopting a source's position.
- Do not simulate conviction with unearned rhetoric. Avoid mechanical or repeated use of formulaic antithesis, rule-of-three parallelism, grand abstractions, and paragraph-closing summary uplift. Vary sentence shape and length while preserving deliberate devices already present in the author's prose.
- Match article perspective. Do not add opening pleasantries, word counts, or meta commentary to the document.

When writing uncovers new evidence, use the same source workflow as planning. Record new reasoning, conflicts, deviations, and follow-ups in thinking. Update prompt open loops or decisions when needed; hand off to `$mf-plan` when the objective, hard constraints, evaluation criteria, research protocol, or overall structure must change.

For `research` and `decision-research` modes, keep the selected output consistent within the authorized scope. Each material turn must leave the article showing the current synthesis or recommendation, comparable evidence, exclusions, and material uncertainty, even when research remains incomplete.

## Incorporate human feedback

Recognize short and multiline Markdown comments beginning with `mf-feedback`. Associate each with its surrounding paragraph or section; Thinking may retain audit notes keyed to the migrated thread ID.

Treat each private `Feedback` item as a Word-style anchored comment thread:

- Treat the private thread as the authoritative current status. Thinking may record reasoning and audit history keyed by `FB-NNN`, but must not carry a separate open/resolved state.
- Preserve its stable `FB-NNN` ID, location and immutable first-line request. Capture the exact original public quote in an `Anchor:` line before revising or migrating a legacy annotation. Keep that original quote when the passage changes. Append dated `Author` and `Agent` replies; never overwrite or delete thread history.
- `[ ]` means open. Implement one open thread at a time, verify the prose satisfies it, append an `Agent` resolution reply describing the concrete change, then change it to `[x]`. A checkmark records verified resolution, not acknowledgement or effort.
- Leave partial, ambiguous, or blocked threads open. Append a dated Agent reply with the changed passage and its evidence locator when you completed part of the request, and name what would satisfy the remainder. Ask for clarification when the missing choice materially changes the result.
- When the user reopens a resolved thread, change `[x]` back to `[ ]` and append the new dated request or reason. Keep the earlier resolution visible.
- New requirements receive new stable IDs. Do not repurpose an old thread or change its original request.
- To defer feedback, require an explicit user reason. Copy the complete thread, stable ID, original request, ordered replies and source anchor to the existing prompt Open Loop, append the reason, verify that history survived, then remove the original. Deferral is not resolution. Without that authorization keep the thread open. If no prompt exists, retain the complete thread at its source anchor and append the authorized deferral reason; do not create a prompt or mark it resolved.

- Classify each annotation before acting. Material — content or phrasing the author supplies — folds into the prose with the author's own wording taking precedence over any rewrite. An instruction — a directive such as cut, move, merge, or emphasize — is executed and never pasted into the prose as content. A single annotation may carry both; separate them.
- Resolve local prose, structure, and style feedback directly.
- Send evidence gaps and changed comparison logic to `$mf-plan`, unless the research is small and necessary to complete the requested revision.
- Migrate a legacy `mf-feedback` annotation into a new open `FB-NNN` thread with its original wording before removing the annotation. Process that thread normally; check it only after implementation, verification, and an appended resolution reply.
- Keep unresolved annotations in place and state what blocks them.
- Promote feedback to the prompt only when it establishes a durable goal, constraint, criterion, protocol, or writing rule.
- Never silently delete feedback.

Feedback is development state. Use `mf output show ID --feedback --json` to read state, original anchors and replies. Open feedback can continue through ordinary drafting and build. Report remaining issues for the author to judge, and honor any explicit delivery constraints. Preserve history with bounded Markdown edits after semantic verification.

## Private content: annotations and internal blocks

For content the author wants to keep in the article source but never publish — a private
note, a discussion aside, a passage written during process discussion that must not ship —
use mind-forge private content instead of `mf-feedback`. `mf build` and `mf publish`
exclude it from every generated artifact while it stays intact in the source file.
Generic private notes never need resolution. Private regions titled `Suggestions` and `Feedback`
are the exception: their stable IDs, threads, and checkboxes carry the selection and resolution
workflow described above, while the blocks themselves remain private and may stay in the source indefinitely.

- **In place, any position**: wrap it in a callout, `> [!mf-private]` (or the explicit
  `> [!mind-forge-private]`); any callout in the `mf-*` / `mind-forge-*` namespace is private
  by default.
- **A whole block file**, in a directory article: set `mind-forge-visibility: private` in
  that block's front matter.
- Both are block-level only (no inline sub-phrase hiding); the first/title block of an
  article can never be marked private front-matter (`mf build` and `mf article lint` fail
  rather than produce a titleless artifact); an unrecognized `mind-forge-visibility` value
  also fails rather than silently publishing.

## Revise old prose with new material

Map the supplied evidence against the old draft first: new facts, conflicts, affected section, original judgment, authorized edits and unresolved choices. Record that map in the same Thinking. Update only durable intent in Prompt and keep source provenance. Preserve valid author sentences and unselected sections verbatim; do not create a second prompt, invent a stance, or rewrite the whole output. When the target and edit are already authorized, perform and verify them without asking again.

## Review and build

1. Verify intent, source support, selected suggestions, author voice and feedback history within the selected output and authorized scope. Partial feedback stays open with a concrete remaining condition; never confuse an attempt with resolution.
2. Use `mf term lint <returned-output-path> --project <project> --json` where applicable. Preview bounded fixes with `--fix --dry-run`; an existing authorization for that exact fix is sufficient to apply using the documented noninteractive flags. Ask only for missing authorization or a material scope change.
3. Reconcile and validate using the selected mode: legacy `mf article index` then `mf article lint`, or Mind/Output `mf mind index` then `mf mind index --check`, scoped with `-p <project> --json`. Read issues and errors; do not replace the CLI with handwritten index edits or treat check success as semantic review.
4. When build is requested or needed for authorized publication, inspect `mf build <selector> -p <project> --dry-run --json`, then run `mf build <selector> -p <project> --format markdown|html --json`. Use the resolved article selector in legacy mode and exact output identity in Mind/Output mode. Use `--out` for an artifact path; global `--output json` controls the response envelope. Open the actual artifact and verify private content is absent. Resolve local evidence and image links from the artifact's location and verify they reach the intended files. Never overwrite source or build sibling outputs implicitly.
5. Nonzero exit requires reading the real error. Repair only authorized prerequisites or report failure and unfinished work. A failed build cannot be replaced by a handwritten artifact or a success claim.

A clean check proves mechanical consistency only. Review evidence, intent, author wording and limited scope separately. When a reliable before/after author revision exists, record its cause in Thinking and promote only durable rules into Prompt; otherwise use explicit feedback and do not invent a delta.

## Continue from the draft

Return readable text and identify the passages revised. At a Mind/Output writing
checkpoint, leave a concrete next action in the same Handoff, with the affected
section and evidence or missing condition a fresh session needs. Link to the
existing Feedback thread by its ID when it owns the remaining request.
Use [mf-review](../mf-review/SKILL.md) for
reader feedback, [mf-plan](../mf-plan/SKILL.md) for a missing or changed source,
and [mf-publish](../mf-publish/SKILL.md) for review of the exact payload,
author confirmation and authorized delivery.
