# The view

The page where a person sees an agent and watches it run. `baori dev` prints its link first. It draws the agent as a picture, with its steps, gates, approvals and data lines, and the picture comes from the compiled plan and the run's events only. Code draws it and no AI is involved, so the screen cannot show something the agent will not do.

## What a person can do

- See every agent in the project with its module, and read one as a picture. A new `baori build` redraws it without a restart.
- Press Play to start a run on the agent's sample, on fakes. The badge says what the run can reach: fakes only, no network, no keys.
- Answer an approval: approve, approve with a change, or decline. The card has no place to write a comment; it shows one that came with an answer from elsewhere. The approver is the fixed `local developer`, which is wording and not a verified person.
- Say whether a write with an unknown outcome happened, for a run that parked.
- Read the run list, open a past run and replay it. A replay starts no run.
- Turn on explain mode, where every box shows its sentence and technical marks are hidden.

## What the milestone claims

The flow compiles to the plan, plays on fakes, pauses for an approval and continues with a changed amount, within 60 seconds. It does not claim safe recovery or race-free approvals. Those claims open when their tests pass in step 7 of the slice, as [the design](../../../../design/first-slice-v3.md#6-the-dev-command-and-the-milestone) says.

## Limits

- There is no editing from the screen, no marketplace or agent card export and no live mode.
- A second Play in one `baori dev` fails. The example's sample refunds order A-1001 and the guard allows that write once per order, so the second run asks for its approval as usual and then fails at the refund with "already done once for order A-1001". The view shows the guard's sentence and does not work around it. Restarting `baori dev` clears it, as runs and that claim live in the guard's memory.
- Runs are gone when `baori dev` stops.
- The narrowest supported window is 1024px wide.

How it works is on [the technical page](technical.md).
