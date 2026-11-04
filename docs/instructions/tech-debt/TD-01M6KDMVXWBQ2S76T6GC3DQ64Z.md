---
id: "TD-01M6KDMVXWBQ2S76T6GC3DQ64Z"
title: "The guard module has no error catalog, so its refusals are not listed as RL-3335 asks"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/modules/guard/features/guard-command/technical.md"
found_in:
  change: "01M6K6D6H9B7D6HW3JH5ZRXY5A"
  issue: null
  stage: "review"
found_by: "review"
session: "b4bd0dcb-8d47-4b58-905c-271b5460c017"
created_at: "2026-11-04T13:58:15.715Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

RL-3335 says every error the guard raises is listed in its module's error catalog at `docs/modules/<slug>/error-catalog.md`, with its sentence, cause and fix. The guard module has no such file on main or on this branch; only `docs/modules/framework/error-catalog.md` exists. Change 01M6K6D6H9B7D6HW3JH5ZRXY5A adds guard refusals (`the plan does not match the contract`, `two plan files declare one agent`, `the guard's plan schema does not compile`, the sibling read, the group binding, a skip that cannot bind, a write kept from starting by a sibling). They are described in `docs/modules/guard/features/guard-command/technical.md` and `api.md`, but not in a catalog.

## Why it is not a fix for this change

The gap covers every guard error and predates this change. Writing the catalog is its own piece of documentation.
