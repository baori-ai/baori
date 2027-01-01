---
id: "TD-01M90E7EV5KGEG5XYGTQYHDEXN"
title: "The dev banner's example answer can name an approver the gate refuses"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/cli/dev/banner.ts"
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: null
found_by: "orchestrator"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T11:49:56.156Z"
reopened_at: null
issue: null
closed_reason: "The banner names the first approver only when every approval of the agents has a slot for them; otherwise the command holds <approver> with a line saying to use a name the approval lists. docker-pass-dev.test.ts AC-16 proves it."
---

## What

`baori dev` prints an example answer for an approval, and since P4-03 it names the first approver in `.baori/approvers.json` instead of `<your name>`. That file is sorted, so in Acme Shop the name is `maya`, and `maya` has no approver slot at the `largeRefund` gate. Copied as printed, the curl is refused there. The approvals address already names who may answer each approval, so a person can swap the name.

Fix later: print an approver who can answer the agent's first approval gate, or say to take the name from the approval. `test/cli-dev-acceptance.test.ts` AC-5 and `test/store-restart-dev-acceptance.test.ts` AC-7 and AC-13 swap `maya` for `sara` until then.
