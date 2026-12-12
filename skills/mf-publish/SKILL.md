---
name: mf-publish
description: Record author confirmation of a current Mind Forge revision, prepare a target payload, or publish with explicit authorization and verify the destination. Use for version confirmation, readiness, publication receipts, and stale approvals.
---

# Confirm and publish a Mind Forge Output

Version confirmation and target approval require a source build. Use the full
Output identity from the authoring or review session.

Resolve the exact Output using [mf-cli](../mf-cli/SKILL.md). Read the current
text and relevant private records. Treat a clear “this version” confirmation
as approval of that revision. When the version is clear, record it in the
same turn, even if the author has yet to choose a target.

## Confirm the version

Use the same full Output identity for each read-only query. Pass exactly one
projection flag per command.

```sh
mf output show projects/notes::brief::design --handoff --json
mf output show projects/notes::brief::design --feedback --json
mf output show projects/notes::brief::design --revision --json
```

Check that `data.revision` identifies the text the author confirmed. Then run
`mf publish ready ID --revision REV --json`.
No build file is needed. The command records the exact default Markdown
digest as `artifact_sha256`. When the author confirmed an artifact you
already inspected, pass its digest using `--payload-sha256`. Read back
`mf publish status ID --json` for the current `confirmation` and state.
Report the confirmed revision. If `confirmation_matches_artifact` is false,
explain that the public revision still has an author confirmation and the
current rendered bytes differ. Show the changed bytes and get approval
before delivering those bytes. Wait for a target and explicit delivery
instruction before proceeding with publication.

## Deliver to an explicit target

1. Read current status both without a target and with `--target NAME`.
   Inspect the target definition. Local targets can return verified receipts.
   Report a `yuque-prompt` result as preparation when the author requests it.
   Follow the existing Legacy Article CLI path for legacy projects.
2. Build the exact Output with `mf build ID --format markdown --json`. Read
   the artifact and verify the current revision and private content exclusion.
   Run `mf publish run ID --target NAME --dry-run --json` to inspect the
   canonical destination and exact target payload digest.
3. Use existing scoped approval when it matches the current revision, previewed
   digest and destination. Otherwise, when the author explicitly requests
   delivery to NAME and `confirmation.artifact_sha256` matches the previewed
   payload, bind it using
   `mf publish ready ID --target NAME --revision REV --from-confirmation --payload-sha256 HASH --json`.
   Check the returned destination against the preview before proceeding.
   If a channel transform or another change produces different bytes, show
   the author the differences and obtain explicit approval of those bytes
   before using `publish ready` for that target without `--from-confirmation`.
   Keep any explicit front matter option consistent in all commands.
4. With explicit delivery authorization and matching scoped approval, run
   `mf publish run ID --target NAME --revision REV --json`. Verify the actual
   destination against `receipt.payload_sha256`. Return the identity, revision,
   target and verified destination. If the outcome is uncertain, check the
   destination and status before retrying. A historical Published receipt
   establishes past delivery. Check `destination_verified` to establish
   whether the destination still contains those bytes.

A new public revision needs author confirmation. Build, preview, approval and
`mf publish update` are separate from delivery. The author decides whether
remaining feedback or evidence gaps affect release.
