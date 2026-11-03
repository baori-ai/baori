# Design system

Status: not defined yet. There is no UI code in the repository. The only visual surface Baori has is the living view (`packages/view`, planned) and later the console. This page records the visual vocabulary the requirements already fix, so the first view code starts from it instead of inventing its own.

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
- A run that stopped: steps up to the failed one, the failed one in red with the reason. A write with an `unknown` outcome shows "outcome unknown, reconciling", never red.

## Still to decide

Colour tokens per data class and status, typography, spacing, icon set, light and dark themes, and accessibility targets. Record them here when the first view code is written.
