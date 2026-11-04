---
id: "TD-01M6JRYRFMDWE5VN697PN44EF3"
title: "An empty answer from /execute counts as a successful write"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/engine/write.go"
  - "runtime/internal/worker/client.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T07:56:39.785Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

A worker answering `{}` on /execute counts as a successful write. `Client.decode` (runtime/internal/worker/client.go:82) accepts any JSON object, and `writer.done` (runtime/internal/engine/write.go:246) records the operation done with a null output. Probed on ad4e3e2 over real HTTP: run completed, step done. The contract says /execute returns `{ output }` or `{ error }`. This is the same looseness as the /condition fault, without the approval consequence.

## Why it is not a fix for this change

No write goes out unapproved. It misreports the outcome, and a refund that did not happen may read as done, which a later step's mapping of the null output would likely expose.

## Follow-up

Require `output` or `error` on /execute. A body with neither has no usable answer and should be treated as unknown, as FR-11 treats no answer.
