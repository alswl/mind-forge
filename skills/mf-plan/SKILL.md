---
name: mf-plan
metadata:
  version: 0.3.0
description: Check evidence as a standalone action, research, plan, or replan a legacy article or a mind and its selected output from an idea, prompt, evidence, draft, or human feedback. Use when defining goals or constraints, collecting and comparing evidence, creating or changing structure, presenting private suggestions for user selection, routing Word-style feedback threads, inspecting progress, or deciding what to investigate next; use mf-write for trial and detailed prose.
---

# Research and plan a mind-forge article

Own problem framing, evidence gathering, comparison, judgment, and the article outline. Let the author's intent, evidence and current draft determine whether to clarify, plan, try a draft with `$mf-write`, or return from writing to planning. A trial draft can help explore an idea before its overall structure is settled.

## Data report handoff

When the author requests a data report, record the reader's question, source
and approved data scope, metric definitions, units, date range, denominator
and missing-data treatment. Hand those inputs to `$mf-report`. Keep exploratory
evidence and private notes in their existing project roles.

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

Prompt holds durable intent; Thinking holds comparisons, conflicts and open questions; Source holds evidence and provenance. Use [Preserve evidence for a Mind](../mf-cli/SKILL.md#preserve-evidence-for-a-mind) for category/bundle sources and the project Source commands for Legacy Articles. Read the saved evidence before relying on it and keep its original bytes and locator. Prompt and Thinking provide context.

In the rest of this skill, “selected output” also means the resolved legacy article source. Prompt/Thinking references remain conditional on existing bindings; they never require backfilling files.

## Resume and save the selected Output

For category or bundle, resolve the exact Output, then run `mf output show <output-identity> --handoff --json` and `mf output show <output-identity> --feedback --json` before editing. Use the returned identity, `editable_path` and `handoff.locations` to read the authored source. Reconcile the returned decision, rework and evidence, open items and next step with the latest author instruction and original evidence. In a fresh session, report the recovered state and next action before revising. With `missing` or an older CLI that lacks the flag, read the existing private notes and bound roles and report any gap. For `invalid` or `ambiguous`, show the diagnostics and locations and resolve the record only when its authority and the authorized edit are clear.

During an authorized creative turn, update one `Handoff` callout in the selected editable Markdown file or one existing author block when a material decision changes, work passes between skills, or a writing checkpoint is saved. Follow the exact four-field format in `$mf-cli`. Summarize the current decision and why a prior approach changed, citing an existing source or identifiable author statement. Preserve open items and the next action, using empty fields for absent information. On later passes carry forward still-relevant reasons, references and open items. Read back with the same CLI before ending the turn. Keep feedback and suggestion states in their own threads and durable intent in any bound Prompt. When no Output exists yet, keep preliminary work in conversation or existing work records. Leave Legacy Article handoff on its existing path.

## Read and reconcile in order

At the start of every turn, read and reconcile:

1. the bound prompt and constitution;
2. registered sources and relevant terms;
3. the thinking ledger;
4. current article source;
5. every `<!-- mf-feedback ... -->` annotation and every `mf-private` suggestion or feedback block in the article.

Use the resolved legacy article bindings or mind roles and output identity as the ownership context. After an authorized CLI lifecycle operation, read back identities, bindings and the mode-specific index validation. Stop on conflicting explicit bindings; never infer mappings from title similarity.

## Maintain the prompt deliberately

Select a mode; record it in existing prompt frontmatter, or retain it with the working decisions when no prompt exists:

- `editorial`: thesis, argument, narrative, and audience are primary.
- `research`: a current synthesis of gathered facts is primary.
- `decision-research`: constraints, comparable candidates, tradeoffs, and an actionable recommendation are primary.

Update the prompt when the objective, audience, scope, hard constraints, evaluation criteria, research protocol, deliverable contract, or intended structure changes. Append dated decisions and mark superseded choices; do not silently rewrite decision history. Keep detailed findings, candidate rows, and transient reasoning out of the prompt.

When the author revises a delivered article and both versions are identifiable, treat the delta as prompt signal: record the observed change and its cause in thinking, keep concrete wording in the selected output, and promote only a durable rule or decision inferred from recurring changes into the prompt as a dated decision, marking any superseded one. If no reliable baseline exists, use only changes the author explicitly identifies; do not reconstruct or guess the delta. Report prompt changes so the author can revert.

Use stable open-loop IDs with severity (`critical`, `major`, `minor`) and status (`open`, `resolved`, `accepted`, `superseded`). Unsupported claims remain evidence gaps.

## Check evidence

When asked to check or fact-check, answer that request directly. Identify the
claim and its location in the current draft, read the saved source and its
provenance, and report what the source establishes, conflicts and unknowns.
For changed evidence, name the prior claim and the exact sections it affects.
Explain what evidence would settle the question or how to narrow the claim.
Preserve the public text on a check-only turn. If the author requests a revised
plan, show what to keep, what to change and what needs evidence before handing
the same Output to [mf-write](../mf-write/SKILL.md).

## Research and materialize

Locate related work, prior decisions and terminology with repository file search.
Use `mf source list` and `mf source show` to inspect registrations, then read the
saved files. Prompts and Thinking provide intent and reasoning context; verify
factual claims against Sources and their provenance. Report missing evidence.

- Ask first only for missing hard constraints that would invalidate the work. Continue with explicit assumptions when uncertainty is non-blocking.
- For comparisons, normalize the basis before ranking: applicable dates, people or units, variant, currency, taxes or fees, cancellation terms, access time, and other domain-specific conditions.
- Distinguish sourced facts, user-provided constraints, and agent inference. Record conflicts and volatility in thinking; reflect material uncertainty in the outline or private planning regions only when it changes the structure or the user's choice.
- Save durable evidence using the resolved Source path and record how it affects judgment in existing Thinking. Update the prompt's outline and open loops when they change.
- In every mode, materialize only the article framework in the public selected output during planning: title and section hierarchy, plus a minimal placeholder only when a heading alone cannot communicate the intended role. Do not draft body paragraphs, examples, transitions, or detailed conclusions at this stage.
- If details would help the author choose a direction, keep them beside the relevant heading as private planning content. Split them into separate, local regions rather than one article-wide dump:

  ```markdown
  > [!mf-private] Suggestions
  > - [ ] SG-001 — Candidate direction A
  > - [ ] SG-002 — Candidate direction B

  > [!mf-private] Feedback
  > - [ ] FB-001 — Original user request, preserved verbatim
  >   - Anchor: Exact original public sentence or unique excerpt
  >   - Author (2026-09-08): Clarification or reply
  ```

  Give each item an article-local stable ID. In `Suggestions`, `[x]` means the user selected that option for `$mf-write`; `[ ]` means it remains unselected. Check a suggestion only when the author explicitly chooses that specific option. A confirmed theme or chapter can guide the outline while its narrower options remain unchecked. Preserve existing selections across drafting.
- Treat each `Feedback` item like a Word comment thread anchored beside the section it governs. The first line is the immutable request. Append dated `Author` or `Agent` replies beneath it; never rewrite earlier messages. `[ ]` means open, `[x]` means resolved by `$mf-write` after implementation and verification. Reopening changes `[x]` back to `[ ]` and appends a dated reason while preserving the earlier resolution.
- The private thread is authoritative for current feedback status. Thinking may reference `FB-NNN` for reasoning and audit history, but must not maintain a competing open/resolved flag.
- Do not invent feedback or resolve private Feedback in this skill. If the user explicitly defers an item, move the complete thread, including its ID, original request and ordered replies, to the existing prompt Open Loop with the explicit reason and source anchor; verify the destination before removing the original; every remaining open Feedback thread is current work. If no prompt exists, keep the complete thread at its source anchor and append the deferral reason; do not create a prompt or mark it resolved.
- Use as many suggestion/feedback pairs as the decisions require, normally adjacent to the section they govern. Keep factual detail and citations in the registered sources or thinking ledger; private blocks should contain concise choices, rationale, and user direction rather than hidden draft prose.
- Prune the plan actively: remove redundant or obsolete headings, duplicated choices, and branches that no longer serve the objective. Preserve substantive authored material and decision history in the appropriate store; preview broad structural deletions before applying them.
- Finish the planning pass with a coherent outline and surface the next choice that affects the work. Keep deferred choices in the planning record. Do not proceed to detailed prose merely because enough evidence exists.

A research turn is complete when the affected existing resources agree: any bound prompt for changed control information, verified Source files for new evidence, any bound thinking for changed reasoning, and the selected source for the current outline and private choices. Preserve feedback status in its authoritative private thread. Missing Prompt/Thinking stores need no backfill; retain necessary decisions privately in the source or, for preliminary research, in conversation. A detailed conclusion remains a `$mf-write` deliverable.

## Process human feedback

Classify legacy Markdown comments beginning with `mf-feedback` before acting:

- Resolve research, comparison, goal, choice, and structure comments here. Record the request and resolution in existing thinking or an anchored private Feedback thread, update the outline, verify the history is preserved, then remove the comment.
- Migrate prose, expression, and local-edit comments into an open private `Feedback` thread with a stable ID and the original wording, then remove the legacy comment. `$mf-write` owns resolution.
- If one comment contains both kinds, resolve the planning part and create an open thread for the writing part.
- Promote feedback to the prompt only when it establishes a durable goal, constraint, criterion, protocol, or writing rule.

Never silently delete feedback. Feedback is development state, not a universal build or publication gate. Report unresolved issues for the author to judge; ordinary planning does not authorize publication. Read Feedback state and locations with `mf output show ID --feedback --json`. Update the private Markdown after semantic review.

For a persistent private aside — a process-discussion note or exploratory passage that must stay in the source but never ship — use mind-forge private content rather than `mf-feedback`: wrap it in a `> [!mf-private]` callout, or set `mind-forge-visibility: private` on a whole block file. `mf build`/`mf publish` exclude it while it stays intact in the source, and it remains directly readable in the authored files. A generic private aside has no workflow state; only private regions titled `Suggestions` or `Feedback` use the checkbox lifecycle defined above. See `$mf-write` / `$mf-cli` for the exact rules (block-level only; the title block cannot be private).

## Move from a rough idea to a draft

Use these steps when the author is planning a deliverable. Preliminary research can stay in conversation.

- Start with the smallest coherent outline the author can react to. Use what the author already supplied. Ask or propose only the next choice that changes what to plan or draft now. Keep later questions pending until they matter.
- On each planning turn, develop the selected chapter or theme. Record its intended point, available material, and the author's choices beside the heading in the existing private planning area or bound Thinking. Keep author sentences supplied for later prose verbatim in that working material. Use a sentence as a public heading only when it serves as a heading and the author requested that treatment.
- End a material turn by identifying what changed and the next concrete action. Save the selected section, decisions, deferred work, and next action in a local private note or existing Thinking. Identify entries in Thinking by the exact selected output or legacy article identity returned by the CLI. Update the record as decisions change. Use existing Suggestions and Feedback for their established roles.
- When the author authorizes prose and the selected section has enough direction for a useful first draft, hand that section to `$mf-write` with its saved context and scope. Unsettled topics elsewhere can stay in the outline. Keep the initial draft small enough to revise as feedback and evidence arrive.

## Hand off by concern

Use `$mf-write` for prose craft, substantive prose revision, assembly and build. Use [mf-review](../mf-review/SKILL.md) for review and [mf-publish](../mf-publish/SKILL.md) for approval and publication. Continue research or structural changes here.

Report changes to the current conclusion, evidence, judgment, open loops, and feedback state. Use JSON envelopes and exit codes; consult `$mf-cli` for exact command behavior.

## Revise an existing mind with new material

Compare the old published draft, the current editable draft and the new material
when supplied. Keep the old draft as evidence and keep public prose intact on a
planning-only turn. In existing Thinking, record what each affected section needs
to do, what the evidence supports or contradicts, where to read it (path and
timestamp or line range), and how to tell when the section is ready. Record the
author's selected direction, wording to preserve verbatim, choices still with the
author, and facts still to verify. Update Prompt only for durable changes.

For a Mind/Output handoff, point from its existing Handoff to those section tasks
and name the next authorized action, or the missing choice or fact that keeps it
in planning. If Thinking is absent, keep the necessary detail in the existing
private planning area on the selected Output. Use the exact Output identity and
read back Handoff so a fresh `$mf-write` session can find the section, evidence
and scope. Keep feedback status in the existing threads.

Read the existing authorization before asking: when the target and scope are already explicit, execute and verify. Nonzero CLI results require inspecting the error and either repairing an authorized prerequisite or reporting the unfinished action. Never call a failed lookup, rename, build, or publication successful.
