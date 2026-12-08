# The living view

**State:** built for the first slice: drawing, playing on fakes, the approval, settling, explain mode and the run list. `packages/view` also holds the tokens in `src/tokens.css`, the bundled fonts in `public/fonts/` and the preview page `public/brand.html`, with the record in `docs/brand/baori.md`. A replay advances beat by beat at story pace with one caption line, and Space pauses it. No editing from the screen, no marketplace or agent card export, and no live mode yet. What a person can do is on [the business page](../features/view/business.md), how it works on [the technical page](../features/view/technical.md), and the guard routes it uses on [the API page](../features/view/api.md).

**Console:** the living view sits in the console shell with nine pages: Living view, Needs you, Run history, Policies, What Momo learned, Source, Controls, Settings and Crypto (`#crypto`, read-only, the same report as `baori crypto`), each a hash in `state/shell/pages.ts`. The story is drawn in rows by part with a step rail, and Bao, the logo's core with two eyes, walks it in place of the Filling Dot, with fixed gestures and a personality seeded from the run id. The pages are described in [the business page](../features/view/business.md) and [the technical page](../features/view/technical.md); Play as a journey, from [docs/design/living-view-journey/](../../../design/living-view-journey/README.md), is built.

## What it is for

Every agent as a picture people can watch: boxes for steps with their sentences underneath, gates as diamonds, approvals saying who and within how long, data lines coloured by how sensitive the data is, and a play button that sends a request through it. Code draws the screen from the compiled plan, within a second of a save, at zero tokens. AI never draws it.

It is the test for every feature: if a step kind, status or setting cannot be seen and trusted here, it is not finished (RL-6887).

## What the manifest fixes

| Item        | Value                                                                                                                                                                                                               |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Entry point | `@baori/view/static/*`, the built bundle                                                                                                                                                                            |
| Build       | `tsc`, then `vite build src --outDir ../static --emptyOutDir`                                                                                                                                                       |
| Depends on  | `@baori/contract`, and exact pins of `react`, `react-dom` and `@dagrejs/dagre`                                                                                                                                      |
| Tests       | `tsx --test test/*.test.ts`, then `scripts/coverage-floor.ts`, failing when any file under `src/state`, `src/diagram` or `src/data` is below 95% lines, branches or functions. It needs a built bundle and Chromium |

## Scope in the first slice

From `docs/requirements.md` section 14, step 5: draw a plan, play a run from the event stream, and explain mode (every box shows its sentence, technical marks hidden).

## Brand

[The brand doc](../../../brand/baori.md) belongs to this module, with `packages/view/src/tokens.css`, the single source of every visual value. Changing the brand is changing those two files, and a test holds them equal. `public/brand.html` previews the palette, both themes, the type scale and motion with no build and no server. The fonts are bundled, with no CDN.

## Design

The visual vocabulary the requirements fix, and what is still to decide, is in the [design system](../../../instructions/design-system/README.md).

## Rules for view code

View code follows the react family in `docs/instructions/rules/react/` (components, state, styling, motion, accessibility, dependencies), next to `docs/instructions/rules/baori/living-view.md`. `npm run rules` runs seven scripts for the checkable ones. `packages/view/test/walk.test.ts` runs axe on the real page in both themes, and `packages/view/test/bundle-size.test.ts` holds the 300KB limit.

On 6 November 2026, axe-core reported 0 violations on `public/brand.html` in Chrome and Firefox. That was a one-off run by hand from a scratch folder, not a repeating check, so nothing holds the result. Safari is unproven: `safaridriver` refuses a session until the owner turns on "Allow remote automation" in Safari's Developer settings. The details are in [the rules check](../../../instructions/stack/README.md#the-rules-check).

The third-party runtime dependencies are `react`, `react-dom` and `@dagrejs/dagre`, pinned exact. The view's `devDependencies` hold `typescript`, `tsx`, the `@types` of node, react and react-dom, and by the owner's ruling `vite`, `playwright` and `axe-core`, each pinned exact. View source imports only those runtime packages, `@baori/*`, `node:*` and its own files inside `packages/view`, and loads nothing from a CDN. The scripts read `packages/view/public` as well as `packages/view/src`, except `public/fonts`, and an override of an allowed package in the view's or the root manifest is a finding. The routes that stay open, the limit the owner accepted, are listed in each rule of the react family under "Open routes". A package outside these lists needs a ruling from the owner.

The bookshelf shows a knowledge search; the module is described in [knowledge](../../knowledge/index/summary.md).
