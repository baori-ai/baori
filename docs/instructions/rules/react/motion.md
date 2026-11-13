# React motion

How the view moves. These rules hold for view code.

<!-- trigger: packages/view/** -->

- Animation durations and easings come from tokens: every `var()` in a transition or animation names a real `--duration-*` or `--ease-*` token of the right kind in `tokens.css`, with no literal fallback, no arithmetic over a token, no template substitution, no negative time, no literal anywhere in an object key's whole value, across lines, in a ternary's branches, a call's arguments or a concatenation, and no local custom property holding a time. Script, style, HTML and SVG files under `packages/view/src` and `packages/view/public`, except `packages/view/public/fonts` are read. Open routes, left to review: timing passed to `element.animate()`; a value held in a variable; `style.cssText` and CSS inside a string or template string, where only a number straight after the property name on its line is flagged; a ternary's condition; and a script block in HTML. Enforced by `.paqad/scripts/rules/react/motion/001-motion-values-from-tokens.mjs`. <!-- @rule RL-f2d7 -->
- Every animation honours `prefers-reduced-motion` with a legible static state. No script checks this: it is read and followed in review. <!-- @rule RL-36cf -->
- Animate `transform` and `opacity` only. No script checks this: it is read and followed in review. <!-- @rule RL-fab5 -->
- The view reads a duration token through one helper that accepts both s and ms. Enforced by `.paqad/scripts/rules/react/motion/002-one-duration-helper.mjs`. <!-- @rule RL-be3b discovered:rd-20261112-100935 -->
