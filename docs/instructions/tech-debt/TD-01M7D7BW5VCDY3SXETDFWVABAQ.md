---
id: "TD-01M7D7BW5VCDY3SXETDFWVABAQ"
title: "hardening-sweep-2 AC-41 counts TD closes against the merge base and is red once merged"
kind: "bug"
severity: "medium"
status: "closed"
files:
  - "test/hardening-sweep-2-delivery.test.ts"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T14:28:44.833Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M7D0XX05ZQK2KE6068BS0NDH: AC-41 reads the fixed list of the 18 TD ids sweep 2 closed from the working tree, and AC-44 and AC-45 compare the fixed commits before and after sweep 2, never the merge base. Tests: test/hardening-sweep-2-delivery.test.ts."
---

## What

## What

`test/hardening-sweep-2-delivery.test.ts` AC-41 (line 58 onward) finds the TDs that run closed by diffing `docs/instructions/tech-debt` against the merge base with main, and asserts at least 10. The sweep-2 PR is merged, so on main and on every later branch the merge base already holds those closes: the count is only what the current branch closes (4 on feature/live-executor), and the test is red. It held only on its own branch.

## Fix

Pin the test to the named sweep-2 TD ids (a fixed list in the test), read each file from the working tree, and assert each is closed and that its closed_reason names tests that exist. Do not diff against the merge base. Check the other sweep-2 root tests for the same merge-base dependency.
