---
name: mf-publish
description: Verify and prepare an exact Mind Forge deliverable, record author confirmation for a revision and target, or publish with explicit authorization and verify the destination. Use for readiness checks, publication receipts, and stale approvals.
---

# Confirm and publish a Mind Forge Output

Use the commands in [mf-cli](../mf-cli/SKILL.md). Resolve the exact Output and
explicit target, read the current text and relevant private records, and
inspect the target definition. An approval to publish must match the selected
Output, exact payload and destination. The author can approve a version and
authorize release in one explicit request or in separate turns. On a resumed
publication request, query `mf publish status ID --target NAME --json` for
the existing approval. Use its revision and matching payload when verified.
If current state is Draft, report the specific mismatch and await the author's
confirmation of the changed input. A request to use an earlier approval does
not approve new bytes or a different channel.

1. Inspect the selected target. Local targets can produce verified publication
   evidence. A `yuque-prompt` target can prepare a prompt when requested.
   Report the generated prompt as preparation. No remote receipt is available
   from that adapter. Keep legacy Article workflows on their existing CLI path.
2. Build the selected Output with `mf build ID --format markdown --json`.
   Read the returned artifact, check that it contains the intended current
   text and excludes private material, and get the public revision with
   `mf output show ID --revision --json`. Use the default artifact path for
   guarded local delivery. Run `mf publish run ID --target NAME --dry-run --json`
   to inspect the canonical destination and exact target payload digest.
   Read the payload the author is confirming, including any front matter policy.
3. When the author confirms those bytes for that target, record it using
   `mf publish ready ID --target NAME --revision REV --payload-sha256 HASH --json`.
   Use the digest from the inspected preview and repeat any explicit front
   matter option. Read back `mf publish status ID --target NAME --revision REV --json`.
   The Readiness record is separate from authorization to deliver.
4. Only on explicit instruction to deliver, run
   `mf publish run ID --target NAME --revision REV --json` with the approved
   front matter policy. Read the receipt and actual destination. Independently
   verify that the destination bytes match `receipt.payload_sha256`. Return
   the identity, revision, target and verified destination. If the result is
   uncertain, inspect the destination and status before retrying. A changed
   revision, payload or destination needs renewed approval. A build, preview,
   or `mf publish update` is insufficient evidence of delivery.

The author decides whether remaining feedback or evidence gaps affect delivery.
Follow any explicit constraints for that draft and channel.
