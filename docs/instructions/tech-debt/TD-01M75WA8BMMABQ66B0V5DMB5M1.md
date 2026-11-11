---
id: "TD-01M75WA8BMMABQ66B0V5DMB5M1"
title: "Repeat records live in guard memory only"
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
created_at: "2026-11-11T18:00:56.410Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

Idempotency-Key and webhook delivery id records sit in the memory store (runtime/internal/store/memory/repeat.go): a restart forgets them and two guards do not share them, so a retry after a restart can start a second run. A durable store takes them over through the Store interface.
