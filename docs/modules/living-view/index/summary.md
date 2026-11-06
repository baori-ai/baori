# The living view

**State:** planned. The brand exists: `packages/view` holds the tokens in `src/tokens.css`, the bundled fonts in `public/fonts/` and the preview page `public/brand.html`, with the record in `docs/brand/baori.md`. The view itself is still planned: there is no component and no test in the package yet. **Package:** `@baori/view`.

## What it will be for

Every agent as a picture people can watch: boxes for steps with their sentences underneath, gates as diamonds, approvals saying who and within how long, data lines coloured by how sensitive the data is, and a play button that sends a request through it. Code draws the screen from the compiled plan, within a second of a save, at zero tokens. AI never draws it.

It is the test for every feature: if a step kind, status or setting cannot be seen and trusted here, it is not finished (RL-6887).

## What the manifest already fixes

| Item | Value |
| --- | --- |
| Entry points | `@baori/view` (main) and `@baori/view/static/*` |
| Build | `tsc`, then `esbuild src/app.ts` bundled to `static/app.js` (ES2022, ESM) |
| Depends on | `@baori/contract` only |
| Tests | `tsx --test test/*.test.ts` |

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 5: draw a plan, play a run from the event stream, and explain mode (every box shows its sentence, technical marks hidden).

## Design

The visual vocabulary the requirements fix, and what is still to decide, is in the [design system](../../../instructions/design-system/README.md).

## Known gap

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.
