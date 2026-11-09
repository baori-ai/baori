---
id: "TD-01M70H55N7S53CZ5KQ5CHD0QBT"
title: "baori dev does not refuse to start in live mode on a grey granted connection"
kind: "follow-up"
severity: "low"
status: "open"
files: []
found_in:
  change: "01M70B75B8TAMCY9ZFP9G8VYVM"
  issue: "18"
  stage: "development"
found_by: "paqad-development"
session: "2d280f41-78fe-4a5e-a1b0-a1bb9b6a55da"
created_at: "2026-11-09T16:09:43.307Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The spec asks that, in live mode, a grey granted connection stops baori dev from starting. baori dev runs only on fakes today, so its startup table is information only and no live-mode refusal exists.

## Why it matters

When dev gains a live mode, it could start with a granted connection that cannot work.

## Fix

When baori dev takes a live mode, use doctorReport in live mode at startup and stop on a report that is not ready, printing the same table.
