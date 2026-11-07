---
id: "TD-01M6VGZA84KKRPSKYWJNKF3QAJ"
title: "Replay captions use refund words for every agent"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "packages/view/src/state/story/caption-decide.ts"
  - "packages/view/src/state/story/caption-flow.ts"
  - "packages/view/src/state/story/summary.ts"
found_in:
  change: "01M6VD4WXSBD8J5ED8NKF3ZKK4"
  issue: "14"
  stage: "review"
found_by: "paqad-review"
session: "e19d0f0b-fd33-423d-8500-563b2b7cf18a"
created_at: "2026-11-07T17:30:19.240Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The slice-1 caption templates follow docs/design/living-view-journey/captions.md, which was written over the refund example. Several words are refund-specific but apply to every agent a replay shows:

- packages/view/src/state/story/caption-flow.ts:27-34 `enter` always says "A ticket arrives: …", and "A ticket arrives: “a ticket”." when the input has no `subject`.
- packages/view/src/state/story/summary.ts:22-25 any numeric `count` reads "N recent refunds".
- packages/view/src/state/story/caption-decide.ts:82, 90, 111, 132 "The order {field} is …", "The refund stops here.", "No money moved.", "Refunded {amount}".

For the demo's refund agent these are right and the storyboard tests pin them. A builder replaying their own non-refund agent in `baori dev` would read refund words. Follow-up: drive these words from the plan (title, job from agent.yaml once contract change 1 lands, field names), or fall back to neutral wording when the plan is not a refund, with the design owner's agreement.
