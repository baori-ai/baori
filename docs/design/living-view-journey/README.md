# The living view as a journey

Status: the accepted design for Play, from 7 November 2026. All nine slices are built: the beat model with the story clock, the camera with the spotlight, the Filling Dot, the approval in the middle of the stage, the ending, the promise with the title card and the credits, the player with presenter mode, danger and failure, and the story file with its poster, video and trailer, in `packages/view` and `baori story`. Since the console redesign Bao, the logo's core with two eyes, walks the ticket in place of the Filling Dot, on a stage drawn in rows: the Filling Dot below is the design as first built, kept as a record, and Bao is described in [the design system](../../instructions/design-system/README.md#the-console-redesign-the-stage-in-rows-and-bao). Still owed: the explain-back test with a non-technical person and the board test on a projector in presenter mode. The decisions are in [the decisions log](../../decisions-during-build.md) under 7 November 2026, "The living view as a journey". The [design system page](../../instructions/design-system/README.md) points here for Play.

## The goal

Pressing Play should feel like watching a short film of the builder's own work. A small dot carries the ticket through every step, the camera follows it, each step explains itself in one plain sentence, a person decides in the middle of the stage, and the story ends with what changed. The builder stands in the spotlight, proud to share it with a colleague and to present it to management as it is, without explaining anything. It is the north star of `docs/requirements.md` section 8 ("the ticket travels, boxes light up") and the recorded tour of section 13.

Why it works, from research on ownership, understanding, trust and sharing: [psychology.md](psychology.md).

## Where it came from

A proof of concept outside this repository, at `/Users/haider.lasani/Desktop/projects/baori/baori-ux-poc`. It plays the contract's refund example (`packages/contract/examples/refund/`) and seven more recordings made from it, in a React and Vite app with no backend and no model. Its code is not carried over; this folder is what it handed back. Evidence lives there:

- `share/refund-story.html`: the whole story in one file, offline, with a double-click.
- `share/refund-story-light.mp4` (89 s, 16:9, presenter mode), `share/refund-trailer-light.mp4` (23 s), the posters in both themes.
- `shots/`: screenshots of every milestone, scenario and variant, in both themes, at 1280 by 720 and 1920 by 1080, with reduced motion.
- `test/story.test.ts`: 14 tests of the beat model, captions, chapters, branching, layout and timing.

Not yet done: the explain-back test with a non-technical person and the board test on a projector. They run on the real build.

## The parts

| Part                                                                   | File                                       |
| ---------------------------------------------------------------------- | ------------------------------------------ |
| What turns a plan and a run into beats, the holds, failures and timing | [beat-model.md](beat-model.md)             |
| One caption template per beat, chapters, stamps, masking for live runs | [captions.md](captions.md)                 |
| New tokens and the neutral light palette                               | [tokens.md](tokens.md)                     |
| What the plan and the events need to carry                             | [contract-changes.md](contract-changes.md) |
| Every beat of all nine recordings, as the player plays them            | [storyboard.md](storyboard.md)             |

## How each plan element looks and moves

| Element          | Looks                                                                                 | Moves                                                                                                                      | Words                                                                                 |
| ---------------- | ------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| Entry            | A filled water-deep circle with a ticket mark; "Start · A ticket arrives" below       | The dot falls into it from above                                                                                           | Start                                                                                 |
| AI step          | Raised card, sparkle mark, kind line, two- or three-line title, one result line       | Lifts into the spotlight; the result line pops in                                                                          | AI · quick model, AI · strong model                                                   |
| Read tool        | Raised card, magnifier mark                                                           | The tool label (`shop · lookup-order`) pops in when called; the result replaces it                                         | Looks up                                                                              |
| Write tool       | Raised card, padlock mark, open until `write.sent`, then shut                         | The lock closes; a failure turns the bar attention with "Failed"                                                           | Changes data                                                                          |
| Code step        | Raised card, scale mark                                                               |                                                                                                                            | Rule                                                                                  |
| Gate             | A diamond with a sluice mark; the condition and "else to ..." below it                | The gate bar lifts and fades when the ticket passes; stays shut, in attention, when it stops                               | Check · Passed, Stopped                                                               |
| Parallel group   | A dashed frame, "At the same time", around its branches                               | The dot splits into one per branch and joins again on the way out                                                          | At the same time                                                                      |
| Sub-agent        | A solid frame with its name; closed, one face ("Check for fraud · no recent refunds") | Opens when the camera dives in: the face fades, its own steps fade in; closes when the dot leaves                          | Small agent                                                                           |
| Approval         | Raised card, person mark, attention accent                                            | When asked: everything dims, the dot turns attention, the approval card rises in the middle; a stamp lands with the answer | A person decides · Waiting, Done, Not needed                                          |
| Skipped approval | Dashed outline, no shadow, muted title                                                | The dot reaches it and moves on                                                                                            | Not needed                                                                            |
| Wait             | Raised card, clock mark                                                               | The clock hand spins fast                                                                                                  | Waits                                                                                 |
| Notify           | Raised card, bell mark                                                                | A small dot leaves the bell for the channel                                                                                | Tells                                                                                 |
| End              | A well: a ringed circle                                                               | Fills with water from the bottom when the run completes; stays empty with an attention ring when it stops                  | Result · What changed                                                                 |
| Line             | 3 px in the line colour                                                               | Turns water once the dot has passed (opacity only); sindoor and dashed downstream of untrusted content                     |                                                                                       |
| Status chip      | A dot and a word beside the kind line                                                 |                                                                                                                            | Done, Working, Waiting, Not needed, Failed, Stopped, Next (only on the one next step) |

There is no tool column: tools appear on their step when called. Baori's technical words ("ai step cheap", "tool reads", "not run") stay available as a switch.

### The dot

Replaced by Bao in the console redesign; this was the first build. The Filling Dot: a small round glass dot, about 14 px on screen however far the camera zooms (scaled by the camera's zoom to the power of minus 0.65, never under 12 px). A crisp 1.6 px rim, a pale glass body, a water level inside, one white glint, one tight contact shadow, no glow.

- It travels along the real line, slow in and slow out, stretching a little along its heading. The water inside leans back as it moves and wobbles still when it lands, with a thin ripple, and it breathes slowly while it rests.
- It fills one step per fact the ticket gathers, arrives full, and pours itself into the well.
- It splits into two smaller twins at a parallel group and merges at the join; it is smaller inside a sub-agent.
- Every state has a colour and a shape: attention with a breathing hollow ring while a person decides; attention with a "!" badge on a failure; grey with a stop square and a frozen level when stopped or declined; sindoor with a still dashed ring when untrusted.

## Play

- **Title card** before the first beat: the agent, its job, its owner, what success looks like, what it must never do, the risk, and one "Play the story" button. This needs contract change 1.
- **The stage:** the camera frames one step at a time, with a hint of its neighbours, large enough to read from the back of a room (capped at 1.5 times per 1280 px of width), and fades the rest to a third. It goes wide only for the title and the credits. The finish frames the last steps and the well, or the step that stopped the run.
- **The ticket** in the top left collects a stamp per step.
- **Honest, always on screen:** "Played at story speed · the real run took 63 seconds", and the cost meter, ticking as the dot moves.
- **One caption** under the stage, with its chapter.
- **The approval** rises in the middle of the stage. A replay continues with the recorded answer when the hold runs out, or with the viewer's answer; a live run holds until the real answer arrives.
- **The receipt** at the end: what changed, who decided, the reply, who was told, the cost against the budget, the real time and how much of it was waiting for a person.
- **Credits:** only who built it ("Built by the support team", else the agent), and "Watch again".
- **The player bar:** a full-width timeline with chapters, beat ticks and the decision flagged in attention; scrub by dragging or with the keyboard; previous, play or pause, next; "Skip to the decision"; half, normal and double speed; Real time.
- **Keys:** Space play or pause, left and right arrows the previous or next beat, D the decision, F presenter mode, Home the start, Esc leaves presenter mode.
- **Remembered** per browser: pace, speed, real time, and every switch.

### Presenter mode

Full screen, 16:9 letterboxed on black, the top bar gone, the player bar floating at the bottom and fading out after two seconds without the mouse. At 1920 by 1080 a step title is about 44 px.

### Reduced motion

Beats and captions advance exactly as before; the dot jumps to where it lands; the camera cuts; the approval card, stamps and receipt fade without moving; the well shows full without filling. Every animation is transform or opacity.

## What did not work in the proof of concept

- A wide shot of the whole journey for the finish: fifteen steps at 1280 px wide make 6 px text, and the receipt covered half of it.
- A countdown ring drawn with `stroke-dashoffset`: it animates an SVG attribute, against RL-fab5. A bar that shrinks with `scaleX` replaced it.
- Stepping to a beat's first millisecond: paused, the dot was still off screen and the step still said "Next". Stepping lands on the beat's settled moment.
- Chapter names under a timeline squeezed beside the buttons: they collided. The timeline has its own full-width row.
- A scrim over the whole stage at the decision: it dimmed the caption too. The caption and the ticket sit above it.
- The approval stamp in the middle of the card: it covered what the approver was shown. It lands on the card's corner.
- A glossy 26 px drop: it covered about 85 px on screen and outshone the step titles. The Filling Dot replaced it.
- dagre for this layout: the plan is a sequence with one group and one sub-agent, so a column per step is all it needs and makes the stepwell and the poster's wrap one-line changes.

## Build order for the real view

Smallest valuable slice first; each is watchable on its own and goes through the normal feature-development path in `packages/view`.

1. **The beat model and the story clock**, pure and tested: beats, timing, one clock `t`, play, pause and speed. It replaces the flat 480 ms replay in `state/replay.ts` and the instant hand-off in `hooks/use-run.ts`. Captions from the templates.
2. **The camera and the spotlight:** frame the current step, fade the rest; plain labels; two-line titles; status words; no tool column. The neutral light palette and the surface tokens land here.
3. **The dot:** travel along the real line, split and join, rest and ripple, fill and pour; the reduced-motion still version.
4. **The approval in the middle:** the hold, the card, the stamp; live runs hold until the real answer.
5. **The ending:** the well, the receipt, story speed and the real duration always on screen.
6. **The contract change for the promise** (`job`, `owner`, `success`, `never` in the plan), then the title card and the credits.
7. **The player:** chapters, scrubbing, skip to the decision, keys, presenter mode.
8. **Danger and failure:** the sindoor dashed dot for untrusted data, attention stops and failures, the fallback beat.
9. **The story file:** player, plan and one run in one HTML file; then the poster, the video and the trailer recorded from it.
