---
id: 'TD-01M79Y6NJJK6F41PANM8KEMRV4'
title: 'Keys and approver links stay their own files instead of moving into the store'
kind: 'gap'
severity: 'low'
status: 'open'
files:
  - 'runtime/internal/keys/keys.go'
  - 'runtime/internal/approvers/approvers.go'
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

The earlier keys ruling D-01M6TKMRVPS5W89C56BFEMCYH9 said API keys move into the store. Ruling D-01M79TFKV3BS71QD9CXZ8ZP6VE keeps `.baori/keys.json`, `.baori/approvers.json` and `.baori/spend.jsonl` as their own atomically written files in the durable store change, proven across a restart.

## Why it matters

Two places hold durable state, so a backup or a move to Postgres must copy the files too, and the earlier ruling stays unmet.
