---
id: "TD-01M75WA8Y1R3WV5D95TST6MTC5"
title: "Rate limit buckets live in guard memory only"
kind: "debt"
severity: "medium"
status: "open"
files: []
found_in:
  change: "01M75RJ5T9SBM8QM2XC7J82AEV"
  issue: null
  stage: "checks"
found_by: "paqad-development"
session: "d664bbb0-4aab-42a3-8385-e891e464d907"
created_at: "2026-11-11T18:00:56.999Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The token buckets (runtime/internal/door/limit.go) are per guard process: a restart refills every bucket and two guards each admit the full burst.
