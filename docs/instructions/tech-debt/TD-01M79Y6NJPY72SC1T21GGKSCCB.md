---
id: 'TD-01M79Y6NJPY72SC1T21GGKSCCB'
title: 'No copy of an embedded store into Postgres'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'runtime/internal/store/embedded/embedded.go'
  - 'runtime/internal/store/postgres/postgres.go'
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

Moving from the embedded file to a Postgres connection starts with an empty Postgres store; nothing copies runs, approvals or memory records across.

## Why it matters

A project that outgrows the embedded file loses its history when it switches, unless it keeps the old file to read.
