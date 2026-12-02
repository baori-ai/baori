---
id: "TD-01M8Q4Y8NANSQDSEPB084ND3BX"
title: "Two debt-records acceptance tests (AC-33, AC-64) fail on main: the engine now names the invocation seam and the overview counts moved"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "test/debt-records-acceptance.test.ts"
found_in:
  change: "01M8PZ3BGC43F2XEMK2R9G2X7E"
  issue: null
  stage: null
found_by: "paqad-development"
session: "9b54a0e2-c031-4388-afbf-59748a643ece"
created_at: "2026-11-30T21:14:27.815Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8TRY4SAF4KDKFS74KZ3FQS9 (W-debt-records): AC-33 now refuses only the removed InvocationSeam type name, and AC-64 derives its counts from the debt files; proven by test/debt-records-acceptance.test.ts."
---

## What

`test/debt-records-acceptance.test.ts` has two tests that fail on main as well as on this branch (checked in a clean worktree of 56a80fb5 on 30 November 2026), so they are not caused by change 01M8PZ3BGC43F2XEMK2R9G2X7E:

- "AC-33: the engine group, run and split code carries no branch split or group time split" fails because `runtime/internal/engine` now names the invocation seam (`branchrun.Parallel`, the doc comment of `runParallel`), which the test's `/InvocationSeam|invocation seam/` pattern refuses. The test was written before branch splitting landed.
- "AC-64: the nine entries this change closed are closed with a reason naming it and are out of the overview list" pins the overview's counts line to `125 open, 153 closed`, a number later changes have moved on.

Fix: update both tests to what is true now (the seam is allowed in the engine, and the counts are checked against the TD files, as test/tech-debt-overview.test.ts already does), or close their ACs as superseded by the change that added the seam.
