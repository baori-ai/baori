---
id: "TD-01M7DC6332NKM0S6QJFQXXSA6E"
title: "Vendor failed-block reason is uncapped and loses its untrusted mark after an unknown attempt"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/connector/attempts.go"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T15:52:58.184Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A vendor's own failure text reaches run events without a length cap or control-character escaping, and loses its untrusted mark once a write was unknown at an earlier attempt.

- `runtime/internal/connector/attempts.go:244-249`: `success()` puts the failed-block reason (for example Slack's `error` field) into `Failure.Message` with secrets removed and `Untrusted: true`, but not passed through the printable/cut helper the schema sentences use. Under the 1 MiB answer cap a broken or hostile vendor can put a long string or control characters into the run's events.
- `runtime/internal/connector/attempts.go:86-88`: when a keyed write was unknown at an earlier attempt, `final()` folds the last `Failure.Message` into a plain `fmt.Errorf`, so the engine's `guardStated.untrusted` flag is lost for that text. The write correctly parks; only the trust label of the quoted vendor words is dropped.

## Fix

Pass the reason through the same printable/cut helper as schema sentences, and keep an untrusted marker (or quote the vendor words as untrusted) in the unknown sentence. Pin with a test: a failed block with a 100 KiB reason containing control characters yields a capped, escaped sentence; a keyed write unknown then answered with a failed block parks with the vendor words marked untrusted.

Found by the review of change 01M7D0XX05ZQK2KE6068BS0NDH (live executor).
