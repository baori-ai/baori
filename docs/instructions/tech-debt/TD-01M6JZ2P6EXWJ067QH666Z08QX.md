---
id: "TD-01M6JZ2P6EXWJ067QH666Z08QX"
title: "A 4xx with no JSON error reads as a stated failure and opens a write's fallback"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/worker/client.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "review"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T09:43:39.966Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

A 4xx with no JSON `error` reads as a stated failure, so on a write it settles that nothing happened and opens the fallback. `runtime/internal/worker/client.go:98-100`. Probed over HTTP on a write with `tries 2` and an `orUse`: `400 not json`, `404` with no body, `400 {}`, `429 {"message":"slow down"}` and `400 {"error":null}` each give 1 send of the write, 1 send of the fallback, run completed. On a read each is final and is not retried. `500 not json` parks with no fallback.

FR-29 was corrected under D-01M6JZDJH3DKC2PBZFGZ7QAD36 to say "below 400", in line with `docs/decisions-during-build.md:215`, so a non-JSON 4xx follows both.

## Why it is not a fix for this change

The owner's bar sends anything needing a worker that breaks the contract to debt, and design 3.5 gives a worker no such answer. A bound fallback stays held to the approved values by FR-40, so no unapproved amount goes out.

## Follow-up

Decide whether only a whole `{ error: { message } }` settles that nothing happened at any status.
