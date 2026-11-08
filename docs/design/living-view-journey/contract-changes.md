# Contract changes

What the real view would need that the plan or the events do not carry today, found while building the proof of concept. Each is still a decision for Baori: none is in the contract yet. Number 1 is needed before the title card and the credits can be built.

## 1. The plan should carry the agent's promise (needed)

**Done** in slice 6: the optional `manifest` block in `plan.json`, type `PlanManifest`.

**What:** `job`, `owner` (`team`, `person`), `success`, `never`, and `riskDrivers` from `agent.yaml`.

**Why:** the title card and the credits are where the builder stands in the spotlight, and the "what it must never do" list is the slide a board asks for. Today the compiled plan carries `title`, `module`, `risk` and `budget` only, so the view, which may read only the plan and the events (RL-a6a7), cannot show them. The proof of concept reads `agent.yaml` directly and says so.

**Shape:** a `manifest` block in `plan.json`, copied verbatim by the compiler: `{ job, owner: { team, person }, success: string[], never: string[], riskDrivers: string[] }`.

## 2. A fallback step needs a known event path (needed)

**What:** when `orUse` takes over, the events should name the fallback with a stable path. The recordings here use `refund.manualRefund` (the fallback's `id` under the step's path) on `fallback.used.fallback` and on the fallback's own `STEP_STARTED`/`FINISHED`.

**Why:** the view must know which box the fallback belongs to. `fallback.used` exists in the schema, but no example shows the path the fallback's own step events carry. Pick one rule and write it into `events.json`.

## 3. A declined approval's step status (decide)

**What:** the declined recording here ends the approval with `STEP_FINISHED status: "stopped", error: "declined by the support lead"` and `RUN_FINISHED outcome: "stopped", stoppedBy: <the approval>`.

**Why:** no example in Baori shows a declined run. If the guard uses another status or error text, the caption template "Stopped at the approval: {error}" still works but should be checked against it.

## 4. Untrusted input at the start (consider)

**What:** a flag on `RUN_STARTED` when the input itself comes from an untrusted source (a webhook ticket), alongside the existing `untrusted` on `STEP_FINISHED` and `data.flow`.

**Why:** today the first sign of untrusted content is the first step that read it, so the entry beat cannot say "this ticket is not trusted" before the drop moves. A flag on the entry would let the story warn one beat earlier.

## 5. One run's events in the story file (note)

**What:** the single HTML file bundles nine recordings (about 450 KB of JSON) to offer the scenario picker. A shared story for one run needs only the plan and that run's events (about 50 KB).

**Why:** the real view has a 300 KB bundle limit. The story file format for Baori should be "player + plan + one run", with scenarios as separate files.

## 6. The approver's role on the answer (consider)

**What:** `approval.answered.by` is an address (`sara@acme.example`). The card and the receipt want "Sara, support lead".

**Why:** with two approvers (`support-lead`, `finance`) the view cannot tell which role each answer filled. Adding `role` to `approval.answered` would make "1 of 2: the support lead said yes" exact.
