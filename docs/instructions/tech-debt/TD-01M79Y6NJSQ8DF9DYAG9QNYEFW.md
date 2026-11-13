---
id: 'TD-01M79Y6NJSQ8DF9DYAG9QNYEFW'
title: 'Doctor on a Postgres store migrates its schema when it reads the version'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'runtime/cmd/guard/store_cmd.go'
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

`guard store` reads a Postgres store version by opening it, which migrates a schema that is behind, as the guard does on start.

## Why it matters

Doctor should only look; today it can move a Postgres schema forward.
