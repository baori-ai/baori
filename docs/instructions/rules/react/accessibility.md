# React accessibility

The view's target is WCAG 2.2 AA. The accessible name and keyboard claims live in one place, RL-0dd4 in `docs/instructions/rules/baori/living-view.md`, and this page does not repeat them. These rules hold for view code; there is no view code yet.

<!-- trigger: packages/view/** -->

- Interactive means a button or a link, never a div with `onClick`. No script checks this: it is read and followed in review. <!-- @rule RL-771d -->
- Focus is visible, using the focus token. No script checks this: it is read and followed in review. <!-- @rule RL-fc56 -->
- Both themes pass basic axe checks. Not yet running: nothing runs axe in this change. It becomes a test-time check written with the view change, under `packages/view/test/`. <!-- @rule RL-1642 -->
