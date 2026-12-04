---
id: "TD-01M902CKET1CYYSCGX0TS13MW9"
title: "baori dev does not rebuild when baori.config.ts or the config folder changes"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Watch the config files as dev does the plans folder, and rebuild on a change. Related to TD-01M6SJG01S34A65MMJ06SDG12B (source files)."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:23:01.794Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

packages/baori/src/cli/dev/landed-plans.ts

## Fix

P3-15. A developer who edits baori.config.ts or a file in config/ while dev runs sees no change until dev restarts. The banner says edits apply after baori build.
