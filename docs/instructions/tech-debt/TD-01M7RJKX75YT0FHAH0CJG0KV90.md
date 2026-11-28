---
id: "TD-01M7RJKX75YT0FHAH0CJG0KV90"
title: "Parallel branches run in one process until the Lambda driver splits them into their own invocations"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "runtime/internal/engine/group.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T00:17:01.127Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

B2 rule 2 (FR-66, ruling D-01M7RGS5BD4M2S547M62KT20K7): on a server, parallel branches of a group stay in one guard process. Running each branch in its own invocation needs the Lambda driver (Phase E), which gives each invocation its own time limit and lets a branch park and resume on its own record.

Land with the Lambda driver: split a group's branches into their own invocations, each resuming from the run's record, with the split function answering split for parallel branches only where the invocation seam is present. A pin test holds today's one-process behaviour until then.

## Stays open (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Cited at decisions:2004 (Q-B2-c) and decisions:2019 of `docs/decisions-during-build.md`. In plain words, the exposure: parallel branches run inside one guard process. When the invocation runs out of time, the run is not cut cleanly at a branch. The group that was running past the time left is resumed from the run's record by the next invocation, and it repeats the work it had not yet saved. Tools with side effects rely on their idempotency key so a repeat is not a second effect. No engine code changes in this change; `TestAC65ParallelBranchesStayInOneProcessOnAServer` still pins today's behaviour.

## Stays open (change 01M8H38H04P9R43F3F1S7BHCNW, ruling OQ11)

Cited by the ruling appended on 2026-11-28 for change 01M8H38H04P9R43F3F1S7BHCNW OQ11 (KEEP OPEN), which reaffirms decisions:2004 (Q-B2-c) and the 2026-11-28 Q7 ruling for branches. In plain words: running each branch in its own Lambda invocation would fan out and join through the store, raising the customer's Lambda and store cost and adding failure modes, while the group time split of OQ10 (runtime/internal/engine/groupsplit) already bounds how long a group runs in one invocation. Branches therefore stay in one process; a group with a branch in flight splits only once every running branch has ended and saved. `split.Branches` still answers continue and `TestAC65ParallelBranchesStayInOneProcessOnAServer` is unchanged.
