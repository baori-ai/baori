---
id: "TD-01M6K0YG3EAXCH2DN22V62PT2S"
title: "A step that succeeded in a group that later failed loses its key on a resume"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/step.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T10:16:19.805Z"
reopened_at: null
issue: null
closed_reason: "Fixed by b9572a5 in change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-34, FR-42): the recorded symptom had already stopped reproducing, and the fix returns the lost key: a resume puts back the saved results of children under a failed group, running nothing. Proved by TestAStepThatSucceededInAGroupThatLaterFailedKeepsItsKeyOnAResume."
---

## What

A step that succeeded inside an optional sequence or parallel group that later failed loses its key after a resume: `replayChildren` in runtime/internal/engine/step.go:63 replays only groups that finished done, and `recordFailedInside` marks only failed or never-run children. A later approval reading the lost key reads false with no mark, so it is skipped and its bound write is sent.

Reproduced by overlay on a hand-written plan: `g` optional sequence with `first` answering risky true and `boom` failing, an unconditional approval, then `large` reading `first.risky`, then `pay`. After the answer the condition read false, 1 skip, 1 send, run completed.

A compiled plan cannot reach it: `packages/baori` refuses `.optional()`, `.orContinue()`, `.orUse()` and `.orStop()` on a parallel line with misplaced-modifier, the flow vocabulary has no sequence line, a required child's failure fails the run, and a sub-agent keeps its own context. Fix when the compiler gains these modifiers or the guard validates plans: replay the saved children of a failed group, running none that never ran.
