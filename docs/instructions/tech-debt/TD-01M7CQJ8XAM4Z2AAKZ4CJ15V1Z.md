---
id: 'TD-01M7CQJ8XAM4Z2AAKZ4CJ15V1Z'
title: 'memory-knowledge-gates AC-48 coverage gate is red on main and on every branch'
kind: 'bug'
severity: 'medium'
status: 'open'
files:
  - 'test/memory-knowledge-gates-acceptance.test.ts'
found_in:
  change: '01M7B12G3D2SGPNPD302FMZSTN'
  issue: null
  stage: 'review'
found_by: 'paqad-review'
session: 'ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5'
created_at: '2026-11-14T09:52:37.265Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

test/memory-knowledge-gates-acceptance.test.ts AC-48 ("each package this change adds gates its tests at 95% coverage") fails on main 80a88717 and on feature/hardening-sweep-2. It is red in every npm test run, so AC-44 (all pass) cannot be met.

## Fix direction

Find the package under the floor named in the failure, raise it or correct the test's package list, on its own change.
