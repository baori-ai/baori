---
id: "TD-01M6HPC5KQKW0YKTX55HTY0NFD"
title: "packages/contract lacks sideEffects: false (RL-98fd)"
kind: "debt"
severity: "low"
status: "closed"
files:
  - "packages/contract/package.json"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-03T21:52:19.056Z"
reopened_at: null
issue: null
closed_reason: "packages/contract/package.json now declares sideEffects false."
---

## What

Pre-existing, not touched by this change. packages/contract/package.json:1 declares no sideEffects (RL-98fd). INV-7 forbids contract edits in the Go runtime change. Fix: add "sideEffects": false to that manifest in a contract change.
