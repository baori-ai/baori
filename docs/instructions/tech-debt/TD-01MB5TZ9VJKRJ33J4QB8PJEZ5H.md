---
id: "TD-01MB5TZ9VJKRJ33J4QB8PJEZ5H"
title: "Each group that ends looks through every saved step of its run"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/replay/open.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T10:40:16.179Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

Each group that ends looks through every saved step of the run for a parked one (`Waits` in `runtime/internal/engine/replay/open.go`). A long loop with a group in each item so costs the square of its length.

Measured by the third late review on a Mac, with two code steps in a sequence for each item: 8000 items took 10.1 s, and 6.1 s before that check was added, which already grew the same way.

## Why it is not fixed now

The time is small beside the calls a loop of that length makes, and the engine is not changed again so late before the release.

## Fix

Keep a count of the parked steps of the run as they are saved, and look through the steps only when it is not zero.
