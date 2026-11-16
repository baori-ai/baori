# The beat model

A specification of what turns a compiled plan and one run's events into the beats of a story. The proof of concept's pure module is the worked example, outside this repository at `/Users/haider.lasani/Desktop/projects/baori/baori-ux-poc`: `src/story/beats.ts`, with `timing.ts`, `chapters.ts`, `captions.ts`, `run.ts`, `branch.ts` and their tests in `test/story.test.ts`. Everything here reads only the plan and the events, except the title card and the credits (see [contract-changes.md](contract-changes.md)).

## Terms

- **Beat:** one moment of the story. The camera looks at one thing, the drop travels at most once, and one caption is on screen.
- **Focus:** the step path the camera frames (`lookups`, `fraud.history`), or `entry`, `end`, `all`.
- **Targets:** where the drop travels in this beat, as layout anchors. Empty means the drop stays where it is.
- **Events of a beat:** a half-open range `[from, to)` over the run's events, ordered by `seq`. Every event belongs to exactly one beat; beats tile the run with no gaps.
- **Before and after:** the run's state folded up to `from`, and up to `to`. While the drop travels the stage shows _before_; when it lands it shows _after_. The fold is the same as Baori's `reduceRun`.

## Beat kinds and what starts them

| Kind       | Started by                                                           | Focus           | Drop travels to                        | Notes                                                                           |
| ---------- | -------------------------------------------------------------------- | --------------- | -------------------------------------- | ------------------------------------------------------------------------------- |
| `title`    | always first                                                         | `all`           | nowhere                                | The title card; no events                                                       |
| `enter`    | `RUN_STARTED`                                                        | `entry`         | the entry, falling in from above       |                                                                                 |
| `step`     | `STEP_STARTED` of an `ai`, `code` or read `tool` step                | the step        | the step's inlet                       |                                                                                 |
| `gate`     | `STEP_STARTED` of a `gate`                                           | the gate        | the gate                               | Its `STEP_FINISHED` says passed or stopped                                      |
| `parallel` | `STEP_STARTED` of a `parallel` group                                 | the group       | every branch at once (the drop splits) | Branch `STEP_STARTED` events belong to this beat, so the branches play together |
| `dive`     | `STEP_STARTED` of an `agent` step                                    | the sub-agent   | the sub-agent's inlet                  | The camera goes in; the sub-agent's own steps appear                            |
| `inner`    | `STEP_STARTED` of a step whose parent is an `agent`                  | the inner step  | the inner step                         | One beat per inner step                                                         |
| `surface`  | `CUSTOM agent.finished`                                              | the sub-agent   | the sub-agent's outlet                 | The camera comes back out; the frame shows the verdict                          |
| `decision` | `STEP_STARTED` of an `approval` that then emits `approval.requested` | the approval    | the approval                           | **Holds** (see below)                                                           |
| `skipped`  | an `approval` beat with `approval.skipped` (or no request at all)    | the approval    | the approval                           | A dashed box marked "Not needed"                                                |
| `answer`   | `CUSTOM approval.answered`                                           | the approval    | nowhere                                | One beat per answer, so "1 of 2" and "2 of 2" each get their moment             |
| `expired`  | `CUSTOM approval.expired`                                            | the approval    | nowhere                                |                                                                                 |
| `wait`     | `STEP_STARTED` of a `wait`                                           | the wait        | the wait                               | Always at story speed; says if the run shortened it                             |
| `write`    | `STEP_STARTED` of a `tool` with `access: write`                      | the step        | the step                               | The lock closes on `write.sent`                                                 |
| `fallback` | `CUSTOM fallback.used`                                               | the failed step | nowhere                                | The fallback's own `STEP_STARTED`/`FINISHED` belong here                        |
| `notify`   | `STEP_STARTED` of a `notify`                                         | the step        | the step                               |                                                                                 |
| `finish`   | `RUN_FINISHED`                                                       | `end`           | the well, if the run completed         | A stopped run frames the step that stopped it                                   |
| `credits`  | always last                                                          | `all`           | nowhere                                | No events                                                                       |

### What stays inside a beat

- A step that starts again (a retry with `attempt > 1`, or an approval resuming after its answer) stays in the beat already looking at it.
- Parallel branches stay in their group's beat.
- A fallback step stays in the fallback beat, but only its own path: the next top-level step opens a new beat.
- `TOOL_CALL_*`, `data.flow`, `cost.updated`, `notify.sent`, `write.sent` never start a beat; they change what the current beat shows.

## Holds

A `decision` beat holds the story for a person. In story time it rests for `pace.hold` (9 s at normal pace). The approval card rises in the middle of the stage. The viewer can:

- answer it (Approve, Approve with a changed amount, Decline) or press "Let the time run out": the player keeps everything played so far and continues with the tail of the matching recording (`splice` in `branch.ts`);
- do nothing: when the hold runs out, the recorded answer plays.

Typing in the card pauses the clock. In Baori's real view, a live run would hold here until the real answer arrives; the hold is the same beat, only its end comes from the stream instead of a timer.

## Failures and stops

- A `gate` or `approval` that stops the run: the step turns marigold with the word "Stopped", the drop turns marigold, and the caption says why. The `finish` beat frames that step, the well stays empty with a marigold ring, and the receipt says "Nothing. No money moved."
- A step that fails: marigold, the word "Failed", the reason on the box and in the caption. If a `fallback.used` follows, the fallback beat shows what took over.
- Untrusted content (`untrusted: true` on `STEP_FINISHED` or `data.flow`): from that step on the drop is sindoor with a dashed ring, the lines it travels are sindoor and dashed, the step gets a dashed sindoor outline and the word "untrusted", and the ticket gets a dashed "untrusted text" stamp.

## Timing

Each beat has a **travel** part (the drop moving, the camera gliding) and a **rest** part. Story time per kind is in `timing.ts`; at normal pace the refund story takes about 85 s including the title and the credits.

| Pace   | Travel  | Rest    | Decision hold |
| ------ | ------- | ------- | ------------- |
| Slow   | 1200 ms | 3600 ms | 12 s          |
| Normal | 900 ms  | 2500 ms | 9 s           |
| Fast   | 600 ms  | 1500 ms | 6 s           |

Speed (½×, 1×, 2×) multiplies on top. **Real time** gives each beat the real gap between its first event and the next beat's, with a 400 ms floor so the eye can land and a 30 s cap so a two-day wait does not take two days; the screen says so. **Reduced motion** sets every travel to zero: beats and captions still advance, nothing travels, the camera cuts.

The clock is one number `t`. Everything on screen is a pure function of `t` and the beats, so pause, scrub, speed and skip need no special cases.

## Chapters

Each beat gets one of Understand, Gather, Check, Decide, Act, Tell (plus Title, Result, Credits). The kind proposes a chapter; the story never goes back to an earlier chapter; a gate belongs to the chapter of what it checks; AI that writes after the decision is Tell. See [captions.md](captions.md#chapters).

## Stamps

Some beats add a stamp to the ticket: the classification, the money and the person found, the fraud verdict, the approval, the refund, the reply, the team told. By the end the ticket carries the whole story. See [captions.md](captions.md#stamps).
