---
id: "TD-01M902CPJFQXVWBA6MFB8C7YZZ"
title: "The per-run cancel path is unreachable in the engine"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Either route a cancel through the run API or remove the dead path."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:04.980Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

runtime/internal/engine

## Fix

Found by the engine-runs work. The engine has code to cancel one run, but no route or caller reaches it, so it cannot be tested through the guard.
