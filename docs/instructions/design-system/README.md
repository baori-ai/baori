# Design system

Status: the brand is defined in [the brand doc](../../brand/baori.md) and [`tokens.css`](../../../packages/view/src/tokens.css), and previewed on `packages/view/public/brand.html`. View code lives in `packages/view/src` and follows the rules in `docs/instructions/rules/react/`. The only visual surface Baori has is the living view (`packages/view`, built for the first slice, with [its scope here](../../modules/living-view/index/summary.md)) and later the console. This page records the visual vocabulary the requirements fix. It also lists modes the first slice does not build, such as live play.

## Where it comes from

`docs/requirements.md` section 8 (the living view) and section 5.6 (data classes). The view is drawn by code from the compiled plan, never by AI, within a second of a save, at zero tokens.

## Fixed vocabulary

| Plan element | How it is drawn |
| --- | --- |
| A flow line | One row; the step's `title` under its box |
| `gate` step | A diamond with its label ("unless type is refund") |
| `approval` step | A box saying who approves, by which channel, within how long; a lock |
| `wait` step | A clock box |
| `orUse` fallback | A small box behind its owner |
| `optional` step | Dashed edges |
| Skipped step | Grey |
| Draft step (from discovery) | Dashed box; solid once built and tested |
| Sequence | Dotted line |
| `parallel` group | A frame around its children |
| `reads` | Thin data lines, coloured by data class |
| Untrusted content | The untrusted mark, carried down the chain |
| Write tool | A lock |
| Service | Its badge (MCP icons where available) |
| Notification | A line out to the channel's logo |

Data classes, in order of sensitivity, each with its own colour: `public`, `internal`, `personal`, `secret` (exported as `dataClasses` from `@baori/contract`).

## Modes the design must cover

- Play: fakes, replay and live. The ticket travels, boxes light up, the approval card opens (shown fields, Approve, Approve with a change, Decline, a comment), the cost meter and clock tick.
- Explain: every box shows its sentence, technical marks hidden, for a non-coder.
- Two zoom levels: the application and the single step.
- One screen for local, staging and production.
- A run that stopped: steps up to the failed one, the failed one in the attention color (marigold, marigold-deep on sandstone) with its state word and the stated sentence. A write with an `unknown` outcome shows "outcome unknown, reconciling", never red.

## Settled elsewhere

Colors, type, spacing, radii, motion and the data class colors live in the brand doc and `tokens.css`, and this page holds no second copy of any value. There is no icon pack: the view draws its own marks. The accessibility target is WCAG 2.2 AA.

## Still to decide

Nothing here. Status colors are settled: running in water; waiting, failed, parked, stopped and unknown in the attention color; done in the accent; skipped muted; sindoor only for danger and untrusted. Every status has its word beside its color.
