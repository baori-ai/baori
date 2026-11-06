# React styling

Where the view's visual values come from. `packages/view/src/tokens.css` is the single source and `docs/brand/baori.md` records it. These rules hold for view code; there is no view code yet, so a green run today proves the scripts work on their fixtures, not that any view follows them.

<!-- trigger: packages/view/** -->

- Every color, font, size, radius and duration comes from `tokens.css`. No script checks this as a whole; the two scripts below check its sharpest parts, and the rest is read and followed in review. <!-- @rule RL-3610 -->
- No hex, rgb or hsl literal outside `tokens.css`. Enforced by `.paqad/scripts/rules/react/styling/001-no-color-literals.mjs`. <!-- @rule RL-cc6b -->
- No inline style object except a computed `transform`: a style prop holds `transform` and nothing else. Enforced by `.paqad/scripts/rules/react/styling/002-style-prop-allowlist.mjs`. <!-- @rule RL-dd44 -->
- No CSS framework, no UI kit, no icon pack: view source imports only react, react-dom, @dagrejs/dagre, `@baori/*`, `node:*` and its own files. Enforced by `.paqad/scripts/rules/react/styling/003-imports-allowed.mjs`. The dependency script under RL-4af6 also refuses such a package in any field of `packages/view/package.json`. <!-- @rule RL-2d58 -->
