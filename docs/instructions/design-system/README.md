# Design system

Status: the brand is defined in [the brand doc](../../brand/baori.md) and [`tokens.css`](../../../packages/view/src/tokens.css), and previewed on `packages/view/public/brand.html`. View code lives in `packages/view/src` and follows the rules in `docs/instructions/rules/react/`. The only visual surface Baori has is the living view (`packages/view`, built for the first slice, with [its scope here](../../modules/living-view/index/summary.md)) and later the console. This page records the visual vocabulary the requirements fix. It also lists modes the first slice does not build, such as live play.

## Where it comes from

`docs/requirements.md` section 8 (the living view) and section 5.6 (data classes). The view is drawn by code from the compiled plan, never by AI, within a second of a save, at zero tokens.

## Play as a journey: the accepted design, being built slice by slice

On 7 November 2026 the owner accepted the design from the journey proof of concept: [docs/design/living-view-journey/](../../design/living-view-journey/README.md). It says how every plan element looks and moves when a run plays: the Filling Dot that carries the ticket, the camera that frames one step at a time, one plain caption per beat, the approval in the middle of the stage, the well and the receipt at the end, the title card and the credits, the player bar, presenter mode and the reduced-motion version. It also moves the light theme from sandstone to a neutral palette. The decisions are dated in the [decisions log](../../decisions-during-build.md). Where that design and the table below differ, the design is where the view is going and the "On screen today" column is what it does now; each row changes as its slice is built, in the order the design gives. The first slice is built: a replay advances beat by beat at story pace, one plain caption line says what the current beat does, and Space pauses and resumes it. Since slice 2 the replay is drawn as a journey: the camera frames the current beat's step large (at most 1.5 times per 1280 px of stage width) and glides there on `--duration-camera`, every other step fades to a third, the steps speak plain words ("AI · quick model", "Looks up", "Check", "A person decides", with "Done", "Working", "Not needed" and "Next" on the one next step), titles keep to two lines, sub-agents are drawn open and there is no tool column. The light theme is the neutral palette. The static plan view and live runs keep the drawing in the table below. Since slice 3 the Filling Dot carries the ticket: a small glass dot that falls into the entry, travels each line, splits into twins at a parallel group and joins on the way out, rests before the step it reached with a slow breath and a thin ripple, fills one step per stamp the ticket gathers and pours into the output; under reduced motion it jumps to where it lands. Since slice 4 a person deciding happens in the middle of the stage: the scrim, the card beside the deciding step, the dot in the attention colour with its waiting ring; a replay counts down to the recorded answer and stamps it, and Play on fakes is a story in real time whose real card waits for the answer. A Technical switch goes back to the technical drawing and the side panel. Since slice 5 the story ends on the well and the receipt, the ticket gathers its stamps, and the stage always says the story speed and the real run's time beside the cost. Since slice 6 every story opens on the title card with the agent's promise and ends on the credits. Since slice 7 a replay has the player bar: the timeline with chapters, beat ticks and the decision flagged in the attention colour, scrubbed by dragging or the keyboard; previous, play or pause, next; Skip to the decision; half, normal and double speed; Real time; and presenter mode, 16:9 on `--color-letterbox` with the bar fading after `--duration-idle`. Speed and Real time are remembered per browser. Since slice 8 the dot has its last states: sindoor with a still dashed ring at `--drop-ring-untrusted` once untrusted text has landed, the attention colour with a "!" badge on a failure that a fallback handles, and grey with a stop badge once the run has stopped. Under `baori dev --live` the badge reads: live models, real tokens, tools on fakes. Since slice 9 a finished run on fakes can be saved as one story file, the player, the plan and the run in one HTML page that plays offline.

## Fixed vocabulary

The middle column is what the requirements fix. The last is what the first slice's screen does, read from `packages/view/src`. Where they differ, the requirement is still open and the screen does not claim it.

| Plan element | How it is drawn | On the screen today |
| --- | --- | --- |
| A flow line | One row; the step's `title` under its box | The row is drawn. A line is dashed until it has run, then solid, and a pulse moves along it while the run is really moving |
| `gate` step | A diamond with its label ("unless type is refund") | As fixed |
| `approval` step | A box saying who approves, by which channel, within how long; a lock | A box with its condition. The answer, its countdown and the comment are on the card in the side panel. The lock stands on the write's line |
| `wait` step | A clock box | A small box with the word `wait`, or `wait for event`; no clock mark |
| `orUse` fallback | A small box behind its owner | No box yet. It counts in the step total and its state is read. In a story the step whose fallback ran says Failed and names the fallback on its face |
| `optional` step | Dashed edges | No mark of its own. Dashes mean not yet run |
| Skipped step | Grey | Muted, with the word `skipped` |
| Draft step (from discovery) | Dashed box; solid once built and tested | Not built. A dashed box means not yet run |
| Sequence | Dotted line | The kind word `sequence`; no dotted line of its own |
| `parallel` group | A frame around its children | A dotted frame with its label |
| `reads` | Thin data lines, coloured by data class | No data lines. Each class is a coloured chip on the step |
| Untrusted content | The untrusted mark, carried down the chain | The word `untrusted` and the marked border, on the step and on what its state carries. In a story the step keeps the dashed border with an Untrusted chip on the surface colour, and the dot carries a still dashed sindoor ring down the chain |
| Write tool | A lock | A lock on the line to the tool |
| Service | Its badge (MCP icons where available) | No badge. The tool is the word `tool` and its name |
| A run parked at its budget | Not fixed by the requirements | A card on the stage and in the side panel, like the approval card: the budget reached, the spend and the limit, a new-limit field, Raise the limit and Stop the run. In a story the wait is its own beat and the receipt has a Budget row |
| An AI step's answer as it streams | Not fixed by the requirements | Live runs only: the step's node shows the newest words and the side panel the whole text, with its state (waiting, writing, done, cut off). Nothing types itself out, and a replay never shows it |
| Notification | A line out to the channel's logo | A line out to the word `channel` and its name; no logo and no lock |

With the panel closed, tools and channels stand in a column on the right edge. With it open, each hangs in a short stub under its step, and a parallel block's hang under the whole block, one row each. The approval card also names the write it binds, with its lock and tool name, so the check being approved is on screen at any width. A stub's line means the same as the column's: dashed for not yet run, solid for done, and a refused write stays dashed.

Data classes, in order of sensitivity, each with its own colour: `public`, `internal`, `personal`, `secret` (exported as `dataClasses` from `@baori/contract`).

## Modes the design must cover

- Play: fakes, replay and live. How Play will look and move is the [journey design](../../design/living-view-journey/README.md): story time by default, real time as a switch. The ticket travels, boxes light up, the approval card opens (shown fields, Approve, Approve with a change, Decline, a comment), the cost meter and clock tick. The first slice builds fakes and replay. A replay advances beat by beat at story pace with one caption line, drawn as the journey with its player bar. Its bar shows a step count and the clock, with spend on the run row and no cost meter. The comment is one optional text field, trimmed, sent with the answer and shown afterwards as plain text. Each Play on fakes takes the agent's next sample, so the demo's four refund fresh orders. A fifth comes back to the first and fails at the refund, and its failure line teaches the unique rule and the restart. Play sends the dev key. Each run row names who started it in words (dev key, key and its name, the schedule, no key). On a guard that refuses the key, a small form states the guard's sentence as an alert and asks once for a key, with one field and "Use this key".
- The frame: with the panel closed the whole drawing fits. With it open the scale stays between 1 and 1.25 from the stage's height, the active step or approval is centred, and dragging, wheel, arrow keys and tabbing reach the rest. Stage edges fade when parts sit off it.
- Explain: every box shows its sentence, technical marks hidden, for a non-coder.
- Two zoom levels: the application and the single step.
- One screen for local, staging and production.
- A run that stopped: steps up to the failed one, the failed one in the attention color (marigold in the dark theme, amber `#B45309` in the light theme) with its state word and the stated sentence. A write with an `unknown` outcome shows "outcome unknown, reconciling", never red.

## Settled elsewhere

Colors, type, spacing, radii, motion and the data class colors live in the brand doc and `tokens.css`, and this page holds no second copy of any value. The journey's new tokens and the neutral light palette are accepted and listed in [its tokens page](../../design/living-view-journey/tokens.md); each lands in the brand doc and `tokens.css` together when the build first uses it. There is no icon pack: the view draws its own marks. The accessibility target is WCAG 2.2 AA.

## Still to decide

Nothing here. Status colors are settled: running in water; waiting, failed, parked, stopped and unknown in the attention color; done in the accent; skipped muted; sindoor only for danger and untrusted. Every status has its word beside its color.
