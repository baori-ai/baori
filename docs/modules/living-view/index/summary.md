# The living view

**State:** planned. The brand exists: `packages/view` holds the tokens in `src/tokens.css`, the bundled fonts in `public/fonts/` and the preview page `public/brand.html`, with the record in `docs/brand/baori.md`. The view itself is still planned: there is no component and no test in the package yet. The brand's tests are at the repository root, in `test/brand-tokens.test.ts`, and the react rule scripts' tests are in `test/react-rule-scripts.test.ts`, `test/react-rule-lists.test.ts`, `test/react-rule-evasions.test.ts`, `test/react-rule-public.test.ts` and `test/react-rule-routes.test.ts`. **Package:** `@baori/view`.

## What it will be for

Every agent as a picture people can watch: boxes for steps with their sentences underneath, gates as diamonds, approvals saying who and within how long, data lines coloured by how sensitive the data is, and a play button that sends a request through it. Code draws the screen from the compiled plan, within a second of a save, at zero tokens. AI never draws it.

It is the test for every feature: if a step kind, status or setting cannot be seen and trusted here, it is not finished (RL-6887).

## What the manifest already fixes

| Item | Value |
| --- | --- |
| Entry points | `@baori/view` (main) and `@baori/view/static/*` |
| Build | `tsc`, then `esbuild src/app.ts` bundled to `static/app.js` (ES2022, ESM). It cannot run yet, see the known gap |
| Depends on | `@baori/contract` only |
| Tests | `tsx --test test/*.test.ts`, failing below 95% lines, branches or functions in `src/**`. With no test and no code to cover, it passes today and proves nothing |

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 5: draw a plan, play a run from the event stream, and explain mode (every box shows its sentence, technical marks hidden).

## Brand

[The brand doc](../../../brand/baori.md) belongs to this module, with `packages/view/src/tokens.css`, the single source of every visual value. Changing the brand is changing those two files, and a test holds them equal. `public/brand.html` previews the palette, both themes, the type scale and motion with no build and no server. The fonts are bundled, with no CDN.

## Design

The visual vocabulary the requirements fix, and what is still to decide, is in the [design system](../../../instructions/design-system/README.md).

## Rules for view code

View code follows the react family in `docs/instructions/rules/react/` (components, state, styling, motion, accessibility, dependencies), next to `docs/instructions/rules/baori/living-view.md`. `npm run rules` runs seven scripts for the checkable ones. With no view code yet, a green run proves the scripts on their fixtures, not that any view follows them. Axe and the bundle size limit do not run in this repository until the view exists: they are rule text only until the view change.

On 6 November 2026, axe-core reported 0 violations on `public/brand.html` in Chrome and Firefox. That was a one-off run by hand from a scratch folder, not a repeating check, so nothing holds the result. Safari is unproven: `safaridriver` refuses a session until the owner turns on "Allow remote automation" in Safari's Developer settings. The details are in [the rules check](../../../instructions/stack/README.md#the-rules-check).

The third-party runtime dependencies allowed are `react`, `react-dom` and `@dagrejs/dagre`, pinned exact. None is installed yet. The view's `devDependencies` hold only the build tools `esbuild`, `typescript`, `tsx` and the `@types` of node, react and react-dom, at any version of that package itself. View source imports only those runtime packages, `@baori/*`, `node:*` and its own files inside `packages/view`, and loads nothing from a CDN. The scripts read `packages/view/public` as well as `packages/view/src`, except `public/fonts`, and an override of an allowed package in the view's or the root manifest is a finding. The routes that stay open, the limit the owner accepted, are listed in each rule of the react family under "Open routes". A package outside these lists needs a ruling from the owner.

## Known gap

`packages/view` has no `tsconfig.json` and no `src/app.ts`, and it is not in the root project references or the root `npm run build`. So `npm run typecheck` does not cover it, and the package's own build script cannot run until the view change adds them.
