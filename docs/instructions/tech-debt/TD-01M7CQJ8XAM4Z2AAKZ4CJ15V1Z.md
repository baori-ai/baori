---
id: 'TD-01M7CQJ8XAM4Z2AAKZ4CJ15V1Z'
title: 'memory-knowledge-gates AC-48 coverage gate is red on main and on every branch'
kind: 'bug'
severity: 'medium'
status: 'closed'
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
closed_reason: 'Closed by change 01M7D0XX05ZQK2KE6068BS0NDH: the coverage gate failed because it diffed against the merge base with main, which holds run 2 once merged, so it found no added package. It and its sibling size test now judge run 2 by its fixed commits before and after (1cc6cbb9, 80a88717), reading the files as run 2 left them. Tests: test/memory-knowledge-gates-acceptance.test.ts.'
---

## What

## What

test/memory-knowledge-gates-acceptance.test.ts AC-48 ("each package this change adds gates its tests at 95% coverage") fails on main 80a88717 and on feature/hardening-sweep-2. It is red in every npm test run, so AC-44 (all pass) cannot be met.

## Fix direction

Find the package under the floor named in the failure, raise it or correct the test's package list, on its own change.
