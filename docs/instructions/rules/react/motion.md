# React motion

How the view moves. These rules hold for view code; there is no view code yet, so a green run today proves the scripts work on their fixtures, not that any view follows them.

<!-- trigger: packages/view/** -->

- Animation durations and easings come from tokens: every `var()` in a transition or animation names a real `--duration-*` or `--ease-*` token in `tokens.css`, with no literal fallback and no local custom property holding a time. Enforced by `.paqad/scripts/rules/react/motion/001-motion-values-from-tokens.mjs`. <!-- @rule RL-f2d7 -->
- Every animation honours `prefers-reduced-motion` with a legible static state. No script checks this: it is read and followed in review. <!-- @rule RL-36cf -->
- Animate `transform` and `opacity` only. No script checks this: it is read and followed in review. <!-- @rule RL-fab5 -->
