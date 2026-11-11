---
id: "TD-01M6TWBRREN9H611NFYQA64GR5"
title: "Protection against a repeated call on a way in"
kind: "follow-up"
severity: "high"
status: "closed"
files:
  - "runtime/internal/server/door.go"
found_in:
  change: "01M6TJ4X618HFMHNTRZMD6V5N6"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "6230a64e-fefc-4a5c-92b1-488ed1aa0bb6"
created_at: "2026-11-07T11:30:07.220Z"
reopened_at: null
issue: null
closed_reason: "Built: Idempotency-Key on http and delivery ids on webhooks resolve to the first run, proven by runtime/internal/door/repeat_test.go and runtime/internal/server/webhook_test.go"
---

## What

## What

Later work from the entries change, the owner's choice. Every call starts a new run, so a caller that retries a refund after a timeout starts a second run and can refund twice. The entries and keys pages warn callers. An idempotency key on the way in, or a duplicate-call window, is needed.
