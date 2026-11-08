# The view

The page where a person sees an agent and watches it run. `baori dev` prints its link first. It draws the agent as a picture, with its steps, gates, approvals and data lines, and the picture comes from the compiled plan and the run's events only. Code draws it and no AI is involved, so the screen cannot show something the agent will not do.

## What a person can do

- See every agent in the project with its module, and read one as a picture. A new `baori build` redraws it without a restart.
- Press Play to start a run on the agent's next sample, on fakes. Each Play takes the next one, so the demo's four samples refund four different orders. The badge says what the run can reach: fakes only, no network, no keys.
- Answer an approval: approve, approve with a change, or decline. One optional comment goes with the answer and shows in the record afterwards as plain text. The approver is the fixed `local developer`, which is wording and not a verified person.
- Say whether a write with an unknown outcome happened, for a run that parked.
- Read the run list, open a past run and replay it. A replay starts no run. It plays beat by beat at story pace, one step at a time, with one plain caption line under the picture saying what happens, written from fixed templates over the plan and the run's events and never by a model. The replay is drawn as a journey: the picture follows the story, one step large in the middle and the rest faded, in plain words with no tool column, and "Next" on the step that comes next. A small glass dot carries the ticket along the lines, splits at steps that run at the same time, fills a little with every fact the ticket gathers and pours into the result at the end. When a person must decide, the card rises in the middle of the stage: in a replay it shows what the approver saw, counts down and then the recorded answer lands as a stamp; Play on fakes is a story told in real time, and its card is the real one, so the story waits for your answer. The story says on screen that it plays at story speed and how long the real run took, with its cost; the ticket in the corner gathers what each step found, and at the end the well fills and a receipt says what changed, who decided, who was told, what it cost and how long a person took. The Technical switch in the header goes back to Baori's technical drawing and the side panel. Space pauses the replay and plays it on, also with focus still on the run chosen from the list; once the replay has ended, Space plays the agent again, as it does outside a replay, and on a run row it plays that run again. The run watched live opens as a replay once it has finished. Each row says who started the run: dev key, key and its name, the schedule, or no key.
- On a guard that refuses the dev key, give a key once in the form the page shows. It is kept for the tab only.
- Turn on explain mode, where every box shows its sentence and technical marks are hidden.

## What the milestone claims

The flow compiles to the plan, plays on fakes, pauses for an approval and continues with a changed amount, within 60 seconds. It does not claim safe recovery or race-free approvals. Those claims open when their tests pass in step 7 of the slice, as [the design](../../../../design/first-slice-v3.md#6-the-dev-command-and-the-milestone) says.

## Limits

- There is no editing from the screen, no marketplace or agent card export and no live mode.
- Every story opens on a title card with the agent's promise and ends on the credits. A replay waits on its title until Play the story or Space starts it; a live run plays through. A replay has the player under the caption: a timeline of its chapters with a tick per beat and the decision marked, to drag or click; previous, play or pause and next; Skip to the decision; half, normal and double speed; Real time; and Presenter mode. The keys are Space to play or pause, the left and right arrows for the previous or next beat, D for the decision, Home for the start and F for presenter mode, which Escape leaves. Moving back on the timeline shows the run as it was at that moment. Speed and Real time are remembered in this browser. A live story has no timeline, as it plays in real time and waits for the real answer; Space pauses it and F presents it. Presenter mode fills the screen at 16:9 on black, without the top bar, and the player fades after two seconds without the mouse. Danger, failure and the story file come in later slices of [the journey design](../../../../design/living-view-journey/README.md).
- The demo has four samples, so four Plays in one `baori dev` each refund a fresh order over 100 EUR. A fifth comes back to order A-1001 and fails at the refund, after its approval: the guard's unique rule allows one refund per order. The failure line says so and says that restarting `baori dev` resets it, since runs and that claim live in the guard's memory. The Approved card then says the run did not finish, so it does not read as a success.
- With the panel open the picture stays at a readable size and keeps the active step or the approval centred, so parts of a long flow sit off the stage. Dragging, scrolling, the arrow keys and tabbing reach them. With the panel closed the whole picture fits, and on a long flow it is then a thin band with small text, near 8px at 1920 wide.
- With the panel open each step that calls a tool or channel shows it under the step, with its lock for a tool, so the guard's checks can be read beside the step. Only tools of steps on the stage can be read, so a hold at 1920 shows one and a hold at 1280 shows none until the picture is moved. With the panel closed they stay on the right edge.
- A declined run still takes a sample: each Play moves on by runs in the rail, whatever their answer, so a fresh order can come round only after the others.
- The approval card names the write the approval lets happen, with its lock and tool name, at every window size.
- Runs are gone when `baori dev` stops.
- The narrowest supported window is 1024px wide.

How it works is on [the technical page](technical.md).
