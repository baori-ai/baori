---
id: "TD-01MB5TZ8JBN4XWFKSA6A5J8Q7B"
title: "A person's word saved on a step but not on its write lists that write as open again"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/answer.go"
  - "runtime/internal/engine/replay/open.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T10:40:14.859Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A person's word on an open write is saved on the step first and on the operation after it. When the update of the operation fails, or the guard dies in between, the operation stays unknown for good, and only a log line says so. When the same run later parks on a second write, the first is listed again as an open write although its step is done, and a person can settle it again. By reading, the answer "did not happen" would then turn the done step into a failed one.

Found by the third late review with a probe. No write is sent again.

## Why it is not fixed now

It needs a store fault at one exact moment and a second open write in the same run, and the engine is not changed again so late before the release.

## Fix

At the start of a drive, settle each operation whose step already has an end. Or leave such an operation out of the list of open writes and refuse a second word on it.
