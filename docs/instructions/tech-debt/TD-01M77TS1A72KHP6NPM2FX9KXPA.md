---
id: "TD-01M77TS1A72KHP6NPM2FX9KXPA"
title: "RL-d85d held: axe cannot judge contrast in the diagram SVG"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - ".paqad/scripts/rules-held/react/accessibility/002-axe-incomplete-results.mjs"
found_in:
  change: "01M77P1C4PNSY5B1DHB9H1T52D"
  issue: null
  stage: "documentation_sync"
found_by: "paqad-documentation-sync"
session: "c0aee51e-6903-4ec4-9444-a380e68c7661"
created_at: "2026-11-12T12:12:32.433Z"
reopened_at: null
issue: null
closed_reason: "RL-d85d runs again with only the diagram SVG left out of the incomplete results; proven by AC-60: axe-runs-outside-diagram-svg, a contrast result axe cannot judge outside the diagram SVG fails the check (packages/view/test/axe-incomplete.test.ts)"
---

## What

RL-d85d (fail on axe incomplete results) is held in `.paqad/scripts/rules-held/react/accessibility/002-axe-incomplete-results.mjs`. axe cannot judge colour contrast inside the diagram SVG, so it leaves those nodes for review and the rule would fail every run. Enforce it once the diagram nodes can be judged or are excluded with a stated reason.

## Closed by the loose ends change (17 November 2026)

By ruling R1 (D-01M7MR1S07Y9F7DB6N6NM5ZSXN), the axe helper in `packages/view/test/walk-support.ts` now fails on incomplete results as well as violations, and leaves out only nodes inside the diagram SVG (`svg.diagram`, named once in `UNJUDGED_BY_AXE`), where axe cannot judge colour contrast. Violations inside the SVG still count. RL-d85d runs from `.paqad/scripts/rules/react/accessibility/002-axe-incomplete-results.mjs` and also refuses an `UNJUDGED_BY_AXE` wider than the diagram SVG, with a fixture for each case. `packages/view/test/axe-incomplete.test.ts` plants a contrast result axe cannot judge: outside the diagram it fails the check (`AC-60: axe-runs-outside-diagram-svg, ...`), inside the diagram SVG alone it is left out, and the same drawing under another class is judged. `test/enforced-rules.test.ts` proves no rule script is held.
