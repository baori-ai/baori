# React accessibility

The view's target is WCAG 2.2 AA. The accessible name and keyboard claims live in one place, RL-0dd4 in `docs/instructions/rules/baori/living-view.md`, and this page does not repeat them. These rules hold for view code.

<!-- trigger: packages/view/** -->

- Interactive means a button or a link, never a div with `onClick`. No script checks this: it is read and followed in review. <!-- @rule RL-771d -->
- Focus is visible, using the focus token. No script checks this: it is read and followed in review. <!-- @rule RL-fc56 -->
- Both themes pass axe checks: `packages/view/test/walk.test.ts` runs axe-core on the real page at test time through the helper in `packages/view/test/walk-support.ts`, which calls `axe.run` with an explicit `runOnly` tag list that includes wcag2a, wcag2aa, wcag21aa, wcag22aa and best-practice. Enforced by `.paqad/scripts/rules/react/accessibility/001-axe-runonly-tags.mjs`. <!-- @rule RL-1642 -->
- The axe helper in packages/view/test/walk-support.ts fails or reports on incomplete results as well as violations. Only nodes inside the diagram SVG (`svg.diagram`, named once in `UNJUDGED_BY_AXE`) are left out of the incomplete results, because axe cannot judge colour contrast inside that SVG and leaves every such node for review; violations there still count, and an incomplete result anywhere else fails the check (ruling D-01M7MR1S07Y9F7DB6N6NM5ZSXN, TD-01M77TS1A72KHP6NPM2FX9KXPA). Enforced by `.paqad/scripts/rules/react/accessibility/002-axe-incomplete-results.mjs`. <!-- @rule RL-d85d discovered:rd-20261112-100935 -->
- AXE_TAGS in packages/view/test/walk-support.ts (and the RL-1642 test and script that pin it) includes wcag21a alongside wcag2a, wcag2aa, wcag21aa, wcag22aa and best-practice. Enforced by `.paqad/scripts/rules/react/accessibility/003-axe-tags-hold-wcag21a.mjs`. <!-- @rule RL-4d9f discovered:rd-20261116-025342 -->
- No axe.run call in packages/view/test turns a rule off with rules: { id: { enabled: false } } or narrows the context with exclude unless an owner ruling is cited beside it. Enforced by `.paqad/scripts/rules/react/accessibility/004-axe-run-keeps-every-rule.mjs`. <!-- @rule RL-a837 discovered:rd-20261116-025342 -->
