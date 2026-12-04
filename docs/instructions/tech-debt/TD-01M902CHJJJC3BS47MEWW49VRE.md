---
id: "TD-01M902CHJJJC3BS47MEWW49VRE"
title: "Baori has no multi-tenancy: one guard serves one company"
kind: "gap"
severity: "low"
status: "open"
files:
  - "Design and build tenants in the store, the keys and the run API. Test script B-12-R step 1 is marked not applicable until then."
found_in:
  change: "01M8ZXX2HN9Y017R16WYKCZJ11"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ede8ade4-7021-4742-bd80-d9ecf614f8fd"
created_at: "2026-12-04T08:22:59.881Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

runtime/internal/store

## Fix

P2-12. A guard holds the runs, approvals and memory of one company. Two companies need two guards. This is by design until multi-tenancy is built.
