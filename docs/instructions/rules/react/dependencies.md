# React dependencies

What the view may depend on. These rules hold for view code.

<!-- trigger: packages/view/** -->

- The view's runtime dependencies are react, react-dom and @dagrejs/dagre, pinned exact. Internal `@baori/*` packages sit outside this third-party list. `devDependencies` hold only the build tools esbuild, typescript, tsx and the `@types` of node, react and react-dom, at any version of that package itself, and vite, playwright and axe-core, each pinned exact, never an npm alias or a url. `overrides` and `resolutions` are read in `packages/view/package.json` and the root `package.json`: one naming react, react-dom or @dagrejs/dagre, at any depth, is a finding, because npm's documentation says it honours overrides at the root, so one there can change what a pinned name installs. Today's root manifest has neither field. Open routes, left to review: an override of any other name, `pnpm.overrides`, and a package in the root manifest's own dependency fields, seen only when the view imports it. Enforced by `.paqad/scripts/rules/react/dependencies/001-allowlist-and-pins.mjs`. <!-- @rule RL-4af6 -->
- The built bundle stays under 300KB gzipped, counting built JS and CSS, with fonts as separate static files. No script checks this: `packages/view/test/bundle-size.test.ts` measures the built bundle at test time. <!-- @rule RL-f986 -->
- Anything new needs a ruling from the owner. No script checks this: a ruling is a person's decision, read and followed in review. The findings under RL-4af6 and RL-2d58 say a ruling is needed. <!-- @rule RL-e247 -->

vite, playwright and axe-core were added by the owner's ruling for the view change, recorded in `docs/decisions-during-build.md`: pinned exact, dev dependencies of `packages/view` only. The axe checks of RL-1642 use axe-core's source under `packages/view/test/`.

- Keep @types/react-dom on the same major.minor as @types/react and react-dom. Enforced by `.paqad/scripts/rules/react/dependencies/002-react-dom-types-version.mjs`. <!-- @rule RL-de62 discovered:rd-20261112-100935 -->
- packages/view/src/diagram/layout.ts uses the Graph and layout types bundled with @dagrejs/dagre instead of a hand-written DagreApi interface reached through an as unknown as cast. Enforced by `.paqad/scripts/rules/react/dependencies/003-dagre-bundled-types.mjs`. <!-- @rule RL-595d discovered:rd-20261112-100935 -->
- Code imports @dagrejs/dagre only through its package entry point, never through a dist/ file path. Enforced by `.paqad/scripts/rules/react/dependencies/004-dagre-entry-point.mjs`. <!-- @rule RL-6373 discovered:rd-20261112-100935 -->
- The view build leaves Vite's build.target at its baseline-widely-available default instead of passing --target esnext. Enforced by `.paqad/scripts/rules/react/dependencies/005-vite-default-target.mjs`. <!-- @rule RL-d3a8 discovered:rd-20261112-100935 -->
- Any Vite config or CLI flag for the view uses Vite 8 names (build.rolldownOptions, oxc, default Oxc/Lightning CSS minifiers) and never build.rollupOptions, esbuild options, build.minify: 'esbuild' or build.cssMinify: 'esbuild'. Enforced by `.paqad/scripts/rules/react/dependencies/006-vite8-option-names.mjs`. <!-- @rule RL-fc5e discovered:rd-20261116-025342 -->
- Only packages/view/src/diagram/layout.ts converts dagre's node x/y (the node centre) to a top-left corner; no other file reads graph.node(...).x or .y directly. Enforced by `.paqad/scripts/rules/react/dependencies/007-dagre-centre-in-layout-only.mjs`. <!-- @rule RL-d3d8 discovered:rd-20261116-025342 -->
