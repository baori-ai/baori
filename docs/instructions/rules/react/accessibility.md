# React accessibility

The view's target is WCAG 2.2 AA. The accessible name and keyboard claims live in one place, RL-0dd4 in `docs/instructions/rules/baori/living-view.md`, and this page does not repeat them. These rules hold for view code.

<!-- trigger: packages/view/** -->

- Interactive means a button or a link, never a div with `onClick`. No script checks this: it is read and followed in review. <!-- @rule RL-771d -->
- Focus is visible, using the focus token. No script checks this: it is read and followed in review. <!-- @rule RL-fc56 -->
- Both themes pass basic axe checks. No script checks this: `packages/view/test/walk.test.ts` runs axe-core on the real page at test time. <!-- @rule RL-1642 -->
