---
id: "TD-01M7RTMKES728NFX6W0BXQD37J"
title: "Only top-level steps split for time; groups must split before the Lambda driver relies on rule 3"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/run.go"
  - "runtime/internal/engine/group.go"
  - "runtime/internal/engine/groupsplit/groupsplit.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T02:37:12.507Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8H38H04P9R43F3F1S7BHCNW under chief ruling OQ10 (2026-11-28, narrowing decisions:2019 for groups). Parallel, forEach, reduce and sub-agent groups split for time at their own child step boundaries through runtime/internal/engine/groupsplit: split.Between with under 60 s left keeps the run running, frees its lease and arms continue-<run>-<unix>, exactly the top-level mechanism, only at the outermost group once no child is in flight and every saved child is durable; a duplicate continue wake does nothing and the resume settles every finished child from its saved result. Tests: TestAC27AForEachSplitAtItsChildBoundaryResumesWithoutRerunningAndMatchesAnUnsplitRun, TestAC28AParallelGroupSplitsOnlyWithNoBranchInFlightAndADuplicateContinueWakeDoesNothing, test/engine-splits-go-acceptance.test.ts."
---

## What

Split rule 3 (continue in the next invocation when time runs low) splits only between top-level steps: runSteps checks
the invocation end only when the frame has no prefix. A long group (parallel, forEach or a sub-agent) runs on inside
one invocation however low its time runs, so on a Lambda driver it can be cut off mid-group. Fix before the Lambda
driver relies on rule 3: let groups split at their own step boundaries and resume from the saved children.

## Stays open (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Cited at decisions:2004 (Q-B2-c) and decisions:2019 of `docs/decisions-during-build.md`. In plain words, the exposure: a run splits for time only between top-level steps. A group (parallel, forEach or sub-agent) that is still running when the time left runs out is not split; if the invocation ends inside it, the next invocation resumes the run from the record and the group repeats the work it had not yet saved. Tools with side effects rely on their idempotency key so a repeat is not a second effect. No engine code changes in this change (`engine/run.go`, `engine/group.go` and `engine/split` are untouched).

## Closed (change 01M8H38H04P9R43F3F1S7BHCNW)

Chief ruling OQ10 of 2026-11-28 (change 01M8H38H04P9R43F3F1S7BHCNW) narrows decisions:2019 for groups and builds the split. In plain words: a group (parallel, forEach, reduce or sub-agent) now splits for time at its own child step boundaries, as the top level does. Before a child starts, `split.Between` is asked; the first child of a group in an invocation always starts, and a later one starts only with 60 s or more left. A child that does not start ends its group with the split outcome; every child already in flight ends and saves; and only the outermost group, with no child in flight below it, keeps the run running and arms `continue-<run>-<unix>`, so the lease is freed after every saved child is durable. The next invocation resumes from the record and settles each finished child from its saved result, so no finished child runs again; a duplicate continue wake meets a finished run or a held lease and does nothing. The logic lives in `runtime/internal/engine/groupsplit`; `group.go` changed with no net code lines and `loops.go` is untouched. Parallel branches still stay in one process (OQ11, TD-01M7RJKX75YT0FHAH0CJG0KV90 stays open).
