---
id: "TD-01M7MF8XB2Q32FNS3SQ4YCRYE0"
title: "A forged hint notice can use up the repeat slot of a real item id, so the genuine status-change notice starts no run"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/door/hint.go"
  - "runtime/internal/server/door.go"
found_in:
  change: "01M7JBAX5RWZFGGSB40TD4Q4SG"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T10:01:37.226Z"
reopened_at: null
issue: null
closed_reason: "Fixed in change 01M7MPMBCM2785WXAR4ZGSHGY9 group 2: the guard reads a hint item with the route's fetch tool before claiming a repeat record and keys the repeat on the id and the package-declared state (Mollie status, refunded and charged back amounts); a failed read keeps nothing and answers 503. Proved by TestTD01M7MF8XB2AC9ForgedHintConsumesNoRepeatRecord (AC-9) and the AC-10 to AC-13 tests in runtime/internal/server/hint_repeat_test.go. Perspective names no state, as get-contact needs a funnel id a notice does not carry; its technical page says so."
---

## What

The unsigned `hint` scheme (runtime/internal/door/hint.go:22-34, runtime/internal/server/door.go:150) dedupes on the notice's id alone, within the route's repeat window. Anyone who learns a Mollie payment id (`tr_...`) or a Perspective `contactId` can post a forged notice for it first. The guard starts a run that fetches the item in its current state (for example, a Mollie payment still `open`). When the genuine notice for the status change (`paid`) arrives later, it is answered as a replay and starts no run, so the paid payment is never acted on. docs/decisions-during-build.md:1559 logs only the benign refund or chargeback case, not this pre-emption by a forged notice. Possible fixes: key the hint repeat on the fetched item's state instead of its id, or give hint routes a short default window and say so in authoring.md.
