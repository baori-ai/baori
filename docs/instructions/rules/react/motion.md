# React motion

How the view moves. These rules hold for view code; there is no view code yet, so a green run today proves the scripts work on their fixtures, not that any view follows them.

<!-- trigger: packages/view/** -->

- Animation durations and easings come from tokens: every `var()` in a transition or animation names a real `--duration-*` or `--ease-*` token of the right kind in `tokens.css`, with no literal fallback, no arithmetic over a token, no template substitution, no literal in a ternary and no local custom property holding a time. Timing passed to `element.animate()`, a value held in a variable and `style.cssText` stay open and are left to review. Enforced by `.paqad/scripts/rules/react/motion/001-motion-values-from-tokens.mjs`. <!-- @rule RL-f2d7 -->
- Every animation honours `prefers-reduced-motion` with a legible static state. No script checks this: it is read and followed in review. <!-- @rule RL-36cf -->
- Animate `transform` and `opacity` only. No script checks this: it is read and followed in review. <!-- @rule RL-fab5 -->
