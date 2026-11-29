---
id: "TD-01M8KYYKNMRAZQBC5J16597C2X"
title: "run.parked is emitted before the parked status is saved, so an immediate parked listing can miss the run"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/write.go"
  - "test/meeting-follow-up-lost-answer.test.ts"
found_in:
  change: "01M8KW7PDSJQEJRMSQZ3QBXH77"
  issue: null
  stage: null
found_by: "orchestrator"
session: "cacb5d7a-1b9b-4f61-86f9-7b858464ed61"
created_at: "2026-11-29T15:32:04.366Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

When a write's answer is lost and the run parks, the guard emits `run.parked` on the run's stream before it saves the run's parked status. A client that reacts to the event by reading `GET /api/parked` straight away can get a listing without the run.

Found by the F8 play of the Meeting Follow-up (change 01M8KW7PDSJQEJRMSQZ3QBXH77). `test/meeting-follow-up-lost-answer.test.ts` re-reads the listing until the run appears, so the play is stable; the guard order is unchanged.

Fix: save the parked status before the event is emitted, in the same transaction where the store allows it, and drop the re-read from the test.
