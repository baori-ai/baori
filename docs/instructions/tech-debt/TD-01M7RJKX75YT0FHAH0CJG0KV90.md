---
id: "TD-01M7RJKX75YT0FHAH0CJG0KV90"
title: "Parallel branches run in one process until the Lambda driver splits them into their own invocations"
kind: "debt"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/engine/group.go"
  - "runtime/internal/engine/branches.go"
  - "runtime/internal/engine/branch_drive.go"
  - "runtime/internal/engine/split/split.go"
  - "runtime/internal/engine/groupsplit/groupsplit.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T00:17:01.127Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8HT3D7RWRDKE506V8H6E9JV under the 2026-11-28 ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV, which cites OQ11, decisions:2004 (Q-B2-c) and Q7, with rulings OQ-C and OQ-D. Where the invocation seam (options.BranchWakes) is present, each plain branch of a parallel group without a saved end is armed once as its own keyed branch wake (wakes.ForBranch), started by an async self-invoke of the function's own ARN with MaximumRetryAttempts 2; the parent pauses running with its lease freed. A branch invocation takes the branch lease, drives only its own child and saves its end once; the last branch to end arms exactly one continue wake by one claim on the group; the resumed group settles every finished branch from its saved end. At most 16 branches per group go away, the rest run in the parent; a required branch failure stops siblings at their next child boundary and fails the group, and a gate holder runs in the parent and is not cancelled. A server has no seam, so its branches stay in one process. Tests: TestAC65ParallelBranchesStayInOneProcessOnAServer, TestAC12WithTheSeamZeroAndOneStayAndAtMostSixteenBranchesGetTheirOwnInvocation, TestAC11EachBranchIsArmedAsItsOwnBranchWakeAndTheParentPausesWithItsLeaseFreed, TestAC13ABranchInvocationDrivesOnlyItsOwnChildAndTheLastToEndArmsOneContinueWake, TestAC14ADuplicateBranchWakeChangesNothing, TestAC15ABranchPayloadNamingAnotherRunOrWorkspaceIsRefused, test/branch-invocations-go-acceptance.test.ts."
---

## What

B2 rule 2 (FR-66, ruling D-01M7RGS5BD4M2S547M62KT20K7): on a server, parallel branches of a group stay in one guard process. Running each branch in its own invocation needs the Lambda driver (Phase E), which gives each invocation its own time limit and lets a branch park and resume on its own record.

Land with the Lambda driver: split a group's branches into their own invocations, each resuming from the run's record, with the split function answering split for parallel branches only where the invocation seam is present. A pin test holds today's one-process behaviour until then.

## Stays open (change 01M8GHKMM2QRQEVQD6NTV1MG49)

Cited at decisions:2004 (Q-B2-c) and decisions:2019 of `docs/decisions-during-build.md`. In plain words, the exposure: parallel branches run inside one guard process. When the invocation runs out of time, the run is not cut cleanly at a branch. The group that was running past the time left is resumed from the run's record by the next invocation, and it repeats the work it had not yet saved. Tools with side effects rely on their idempotency key so a repeat is not a second effect. No engine code changes in this change; `TestAC65ParallelBranchesStayInOneProcessOnAServer` still pins today's behaviour.

## Stays open (change 01M8H38H04P9R43F3F1S7BHCNW, ruling OQ11)

Cited by the ruling appended on 2026-11-28 for change 01M8H38H04P9R43F3F1S7BHCNW OQ11 (KEEP OPEN), which reaffirms decisions:2004 (Q-B2-c) and the 2026-11-28 Q7 ruling for branches. In plain words: running each branch in its own Lambda invocation would fan out and join through the store, raising the customer's Lambda and store cost and adding failure modes, while the group time split of OQ10 (runtime/internal/engine/groupsplit) already bounds how long a group runs in one invocation. Branches therefore stay in one process; a group with a branch in flight splits only once every running branch has ended and saved. `split.Branches` still answers continue and `TestAC65ParallelBranchesStayInOneProcessOnAServer` is unchanged.

## Closed (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling OQ-A)

Closed by the 2026-11-28 ruling OQ-A of change 01M8HT3D7RWRDKE506V8H6E9JV, which cites OQ11, decisions:2004 (Q-B2-c) and Q7. The owner directed the build, so OQ-A supersedes the OQ11 keep-open ruling without editing it. In plain words: on Lambda, each branch of a parallel group can now run in its own invocation, with its own time limit. On a server nothing changes: there is no invocation seam, so `split.Branches` answers continue and the branches stay in one process.

How it works. `split.Branches` answers split only where the invocation seam (`options.BranchWakes`) is present and the group has two or more branches; `split.Own` caps the branches that go away at 16 (ruling OQ-D), and the rest run in the parent's invocation. A branch goes away only when nothing under it can pause the run for a person or an outside answer: read tools, code, notify, memory, knowledge and the groups made of them. A gate holder, a write, a slow tool, an AI step, research, approval, wait or waitFor keeps the branch in the parent. The parent claims each away branch once per run, group and branch (`store.ClaimUnique`) and starts its keyed wake (`wakes.ForBranch`) through the seam, which on Lambda is an async self-invoke of the function's own ARN with `MaximumRetryAttempts` 2 (ruling OQ-C). The parent then pauses running and lets its lease go. A branch invocation takes the branch's lease, so a duplicate delivery changes nothing, drives only its own child from the run's record and saves its end once. Under the run's lock, the last branch to end wins the one claim on the group and arms exactly one continue wake. The resumed group settles every finished branch from its saved end and never runs it again. A required branch failure stops its siblings at their next child boundary and fails the group, and a gate holder is not cancelled.
