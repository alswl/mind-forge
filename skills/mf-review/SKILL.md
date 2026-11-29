---
name: mf-review
description: Read and discuss an actual Mind Forge draft or outline. Use for requested critique, inline Feedback threads, chat feedback, a reader's interpretation, or locating a claim that needs revision or an evidence check.
---

# Review the current text

Use the provided text if the author supplied a chat draft. For a saved draft,
resolve the precise Output using [mf-cli](../mf-cli/SKILL.md). Read the selected
editable source or scoped blocks and the current `--feedback` and
`--handoff` projections. Check relevant saved Sources when a claim needs
verification. Use the same resolved identity for readback and handoff. For
legacy Articles, use the existing selector and private Markdown.

- Answer the requested review question with what a reader understands. Quote
  or identify the actual sentence or section, explain what leads to that
  reading, and state what is still uncertain. For an evidence gap, distinguish
  missing evidence from evidence that contradicts the claim.
- Treat chat feedback as discussion unless the author asks to apply it. If
  future turns need to recover a material chat decision, its evidence or an
  open question, save it in the selected Output's private Handoff. A chat-only
  discussion can leave the source byte-identical.
- When the author requests inline feedback, create or append to the selected
  Output's private Feedback thread using the [Markdown format](../mf-cli/SKILL.md).
  Copy the exact original public sentence or a unique literal excerpt into
  the `Anchor:` line before revisions. Keep the original request, ID and
  replies. Verify the saved thread with `mf output show ID --feedback --json`.
  Treat missing and ambiguous matches as such and report their location.
- For feedback-only requests, preserve the public body and verify the revision
  before and after writing private annotations. When explicit feedback asks
  for a text edit, use [mf-write](../mf-write/SKILL.md) for that separate action.
  A handled thread retains its original quote even when its match becomes missing.
- Offer the next action only where it follows from the review. Point a local
  phrasing issue to mf-write, a claim with missing or changed support to
  [mf-plan](../mf-plan/SKILL.md) for an evidence check, or a settled draft to
  author confirmation through [mf-publish](../mf-publish/SKILL.md).
