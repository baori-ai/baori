---
id: "TD-01M6KB1MSGTS7DVEAAER7Y65K4"
title: "The schema copy test runs only under npm run test:go"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/plan/plan.schema.json"
found_in:
  change: "01M6K6D6H9B7D6HW3JH5ZRXY5A"
  issue: null
  stage: "review"
found_by: "documentation_sync"
session: "b4bd0dcb-8d47-4b58-905c-271b5460c017"
created_at: "2026-11-04T13:12:48.670Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The test that holds `runtime/internal/plan/plan.schema.json` byte-equal to `packages/contract/schema/plan.json` runs only inside `npm run test:go`. The repository has no workflow files, so nothing runs it on a pull request. A contract edit pushed without that command leaves the guard refusing or accepting plans by the old schema, with no signal.

## Why it is not a fix for this change

Automatic checks on pull requests are a non-goal of change 01M6K6D6H9B7D6HW3JH5ZRXY5A (FR-44).

## Follow-up

Run `npm run test:go` on every pull request once the repository has workflows.
