---
id: "TD-01M6X5XEZYAD08VERY0FTEV4XQ"
title: "The journey drawing's start says A ticket arrives for every agent"
kind: "follow-up"
severity: "low"
status: "open"
files:
  - "packages/view/src/components/diagram/node/EndPoint.tsx"
found_in:
  change: "01M6X57R8QW7HWJYERA3643T58"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-review"
session: "9d2620ea-43ca-487d-8a5a-304063cc52c8"
created_at: "2026-11-08T08:55:33.090Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

In the journey drawing, the entry node's plain words are fixed in `packages/view/src/components/diagram/node/EndPoint.tsx`: "Start · A ticket arrives", as the journey README draws it for the refund example. The replay's captions now take their noun from the plan (TD-01M6VGZA84KKRPSKYWJNKF3QAJ), but the drawing does not, so a non-refund agent's journey still says a ticket arrives under its start.

## Follow-up

Pass the plan's noun (`nounOf` in `packages/view/src/state/story/caption-context.ts`) to the entry node through the journey, so the drawing and the captions say the same thing.
