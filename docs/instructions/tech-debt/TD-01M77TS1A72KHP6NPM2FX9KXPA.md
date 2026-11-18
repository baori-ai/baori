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

## Why it stays open after the loose ends change (17 November 2026)

Ruling R1 asked to close this by leaving only the diagram SVG out of the incomplete results, so RL-d85d runs everywhere else. That was built and measured, and it does not hold: under ruling R2 the item stays open.

- The helper now has the check. `axeViolations(page, 'incomplete')` in `packages/view/test/walk-support.ts` runs axe with the diagram SVG (`svg.diagram`, named once in `UNJUDGED_BY_AXE`) hidden, so its nodes are not judged and it no longer stands over the rest of the page, and returns every incomplete result left. `packages/view/test/axe-incomplete.test.ts` plants a contrast result axe cannot judge: outside the diagram it is returned (`AC-60: axe-runs-outside-diagram-svg, ...`), inside the diagram SVG alone it is left out, and the same drawing under another class is judged.
- The held script is ready. `.paqad/scripts/rules-held/react/accessibility/002-axe-incomplete-results.mjs` also refuses an `UNJUDGED_BY_AXE` wider than `'svg.diagram'`, with a fixture for each case.
- What fails. Failing the page tests on those results turned 10 view tests red, measured with axe-core 4.14.0 in Chromium. The diagram SVG explains most of them: axe reads its unclipped box as covering the run list, the filters and the cards (`bgOverlap`), and hiding it clears those. What is left lies outside the SVG: the story player's segment names, time and speed buttons, the story caption and owner line (`bgOverlap`), the notebook and bookshelf panels (`bgOverlap`), the stage hint, whose background is the stage's `::before` and `::after` fades (`pseudoContent`), the shelf arrow glyph (`nonBmp`), and a line of the success list (`elmPartiallyObscuring`). The suites are `page-credits`, `page-danger`, `page-presenter`, `page-reconfirm`, `page-story-file`, `walk-story` and `walk`.
- Leaving out more than the diagram SVG is outside the ruling, and changing the player, story and panel styles to suit axe is view work outside this change.

What an operator or a later change does instead: check those parts by hand for contrast in both themes (the light and dark tokens are in `packages/view/src/tokens.css`), and when the player, caption, panels and hint are reworked, give each a solid background axe can read, then call `axeViolations(page, 'incomplete')` beside each `axeViolations(page)` and move the held script back under `.paqad/scripts/rules/`.
