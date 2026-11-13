---
id: "TD-01M6JRYSMHHBJHWP6HFNSZD920"
title: "With --allow-remote anyone who reaches the port can approve a write"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/guard/serve.go"
  - "runtime/internal/server/approvals.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:40.964Z"
reopened_at: null
issue: null
closed_reason: "The guard refuses POST /api/approvals/{id} from a peer not on loopback whatever its key, and the dev key passes from loopback only (hardening sweep 2, FR-2). Tests: TestAC4AnAnswerFromAnotherMachineIsRefusedWhateverItsKey, TestTD01M6JRYSMHTheDevKeyFromAnotherMachineIsRefusedOnFakes."
---

## What

With `--allow-remote` anyone who reaches the port can approve any write under any name. The API has no authentication (docs/modules/guard/features/guard-command/technical.md:23), FR-16 accepts the name as given "since the guard listens on localhost only", and `--allow-remote` removes that premise while `POST /api/approvals/{id}` stays open (runtime/cmd/guard/serve.go:47). On loopback any local process can too. Non-browser clients send no Origin, so the origin check does not stop them.

## Why it is not a fix for this change

It is the slice's stated limit: the design gives names as unverified, and identity is out of scope. Nothing compiled changes it. The flag is off by default and documented.

## Follow-up

Needs the owner's view before the guard runs anywhere shared: an approver identity, or refusing approval answers from non-loopback peers until one exists, as `POST /api/events` already does.

## Resolution

The owner chose to refuse approval answers from peers not on loopback until approver sign-in exists. The guard answers 401 to no key and to the dev key from another machine, and 403 with a sentence to any named or operator key from another machine, and records nothing. Named tests: `TestAC4AnAnswerFromAnotherMachineIsRefusedWhateverItsKey` (runtime/internal/server/remote_answer_test.go) and `TestTD01M6JRYSMHTheDevKeyFromAnotherMachineIsRefusedOnFakes` (runtime/internal/door/decide_test.go).
