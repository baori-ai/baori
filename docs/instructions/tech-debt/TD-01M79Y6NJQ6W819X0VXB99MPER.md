---
id: 'TD-01M79Y6NJQ6W819X0VXB99MPER'
title: 'Finished runs are kept with no time limit'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'runtime/internal/store/sqlstore/runs.go'
found_in:
  change: '01M79SPBWF7HQBXNH7SZVRHYNT'
  issue: null
  stage: 'development'
found_by: 'paqad-development'
session: 'd6affb52-d3fe-4a78-914a-8a4aa29a0690'
created_at: '2026-11-13T08:30:00.000Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

Finished runs, their steps and events are kept forever; the run list is paged at 100, so the view stays fast, but the store grows with history.

## Why it matters

A long-lived deployment needs a retention period for finished runs.
