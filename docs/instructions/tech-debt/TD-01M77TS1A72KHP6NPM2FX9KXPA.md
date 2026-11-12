---
id: 'TD-01M77TS1A72KHP6NPM2FX9KXPA'
title: 'RL-d85d held: axe cannot judge contrast in the diagram SVG'
kind: 'follow-up'
severity: 'medium'
status: 'open'
files:
  - '.paqad/scripts/rules-held/react/accessibility/002-axe-incomplete-results.mjs'
found_in:
  change: '01M77P1C4PNSY5B1DHB9H1T52D'
  issue: null
  stage: 'documentation_sync'
found_by: 'paqad-documentation-sync'
session: 'c0aee51e-6903-4ec4-9444-a380e68c7661'
created_at: '2026-11-12T12:12:32.433Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

RL-d85d (fail on axe incomplete results) is held in `.paqad/scripts/rules-held/react/accessibility/002-axe-incomplete-results.mjs`. axe cannot judge colour contrast inside the diagram SVG, so it leaves those nodes for review and the rule would fail every run. Enforce it once the diagram nodes can be judged or are excluded with a stated reason.
