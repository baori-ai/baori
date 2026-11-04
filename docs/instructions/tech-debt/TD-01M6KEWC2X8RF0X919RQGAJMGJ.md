---
id: "TD-01M6KEWC2X8RF0X919RQGAJMGJ"
title: "No test fails if runParallel stops taking its frame from parallelFrame"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/gate_fence_test.go"
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M6K6D6H9B7D6HW3JH5ZRXY5A"
  issue: null
  stage: "review"
found_by: "review"
session: "b4bd0dcb-8d47-4b58-905c-271b5460c017"
created_at: "2026-11-04T14:19:50.218Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`runParallel` takes its frame from `parallelFrame`, which reads the children's saved results so a group entered again on a resume knows at once that a sibling ended it. `TestAResumedGroupKnowsASiblingEndedItBeforeAWriteStarts` reads that fence through the test export `FenceOnEntry`, which calls `parallelFrame` itself. So if `runParallel` built its own frame with an empty fence, every engine test would stay green: three `-race -count=60` runs of that test all passed under that mutation. The replayed sibling raises the fence anyway once it settles, so such a change would only open a race, in which a resumed write could start before the replay raised the fence. Emptying `parallelFrame`'s scan does turn the test red. Only the one call in `runParallel` is unpinned.

## Why it is not a fix for this change

The code is correct by reading, and a replay touches no seam a test could hold, so a deterministic test would need a new seam in the engine for this one line.
