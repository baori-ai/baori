# The caption templates

One plain sentence per beat, from a fixed template over the plan and the events. No model writes any of it. The worked example is `src/story/captions.ts` in the proof of concept (`/Users/haider.lasani/Desktop/projects/baori/baori-ux-poc`); the full output for every recording is in [storyboard.md](storyboard.md).

Notation: `{title}` is the step's `title` from the plan; `{x.y}` is a value from an event; _italics_ is a rule, not literal text.

The table was written over the refund example, so its examples read in refund words. No word is fixed to refunds: each comes from the plan the story tells, and is neutral where the plan gives nothing.

| Word in the refund examples                                             | Where it comes from                                                                                   | Neutral when the plan gives nothing              |
| ----------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| ticket (in "A ticket arrives", "The ticket's own words", "Ticket 4812") | the single word after "a" or "an" in the promise's `job`, when a plain verb or preposition follows it | request                                          |
| order (in "order 1042", "The order total is")                           | the id of the step whose output or read it is, in plain words                                         | id, or the field alone                           |
| customer (in "customer since 2019")                                     | the id of the step whose output it is                                                                 | since 2019                                       |
| recent refunds (in "3 recent refunds")                                  | the title of the step, when it reads `Count {what}`                                                   | count 3                                          |
| refund (in "The refund stops here.")                                    | the plan's `title`                                                                                    | run                                              |
| No money moved.                                                         | said only when a risk driver in the promise names money                                               | Nothing was changed. (the receipt says Nothing.) |

`test/story-neutral.test.ts` in `packages/view` holds this: an invoice review agent tells its whole story with no refund word.

## Per beat kind

| Beat                    | Template                                                                                                                                                              | Values used                                                                                                              | Example                                                                                                                      |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------- |
| title                   | `{plan.title}. {agent.job}`                                                                                                                                           | plan `title`; `job` from agent.yaml (contract change)                                                                    | Refund. Decide whether a ticket is a refund request, check it, and issue the refund with a reply.                            |
| enter                   | `A ticket arrives: “{input.subject}”. It says: “{input.body}”` _body cut at a word near 80 characters_                                                                | `RUN_STARTED.input`                                                                                                      | A ticket arrives: “Refund for order 1042”. It says: “I want my money back…”                                                  |
| step, AI, short answer  | `{title}: AI reads it and answers “{output}”.` _plus "The ticket’s own words are marked untrusted from here on." when `untrusted`_                                    | `STEP_FINISHED.output`, `.untrusted`                                                                                     | Classify the ticket: AI reads it and answers “refund”.                                                                       |
| step, AI, long text     | `{title}: AI writes “{output}”` _cut near 90 characters_                                                                                                              | `STEP_FINISHED.output`                                                                                                   | Draft the reply: AI writes “Hi Nadia, we are sorry…”                                                                         |
| step, read tool or code | `{title}: {summary of output}.`                                                                                                                                       | `STEP_FINISHED.output` read by field names                                                                               | Count recent refunds: 0 recent refunds.                                                                                      |
| gate, passed            | `Check that {condition.label without "unless"}: yes, so it carries on. If not, it would go to {otherwise.to}.`                                                        | plan `condition.label`, `otherwise.to`                                                                                   | Check that type is refund: yes, so it carries on. If not, it would go to support.                                            |
| gate, stopped           | `Check that {label}: no. The run stops here and hands it to {otherwise.to}.`                                                                                          | `STEP_FINISHED.status = stopped`                                                                                         | Check that it looks clean: no. The run stops here and hands it to the fraud team.                                            |
| parallel                | `{title}, at the same time: {summary of each branch, joined by ;}.`                                                                                                   | each branch's `STEP_FINISHED.output`                                                                                     | Look up the order and customer, at the same time: order 1042, 140 EUR, delivered; Nadia Verhoeven, customer since 2023.      |
| dive                    | `{title}: a small agent of its own, “{plan.title}”, with {n} steps. Let us look inside.`                                                                              | the sub-plan                                                                                                             | Check for fraud: a small agent of its own, “Fraud check”, with 2 steps. Let us look inside.                                  |
| surface                 | `Back out of the {plan.title}: {output.reason}, {ok described}{ (risk score {score})}.`                                                                               | `STEP_FINISHED.output`; the `ok` field's `description` from the plan schema, negated when false                          | Back out of the fraud check: No recent refunds, it looks clean (risk score 0.05).                                            |
| decision                | `The order {check.read} is {value}, {over/under} {check.value}, so {approvers} must say yes{, both of them}, within {within}.`                                        | plan `condition.check`, `approvers`, `count`, `within`; the value read from the run                                      | The order total is 140, over 100, so the support lead must say yes, within 2 days.                                           |
| answer                  | `{Name} approved{ with a change: {new} instead of {proposed}}. “{comment}”{ That is {received} of {needed}.}` / `{Name} declined. “{comment}” The refund stops here.` | `approval.answered`; `approval.requested.proposed`                                                                       | Sara approved with a change: 120 EUR instead of 140 EUR. “Partial refund, the jacket can be kept.”                           |
| expired                 | `Nobody answered within {within}, so the run stops safely. No money moved.`                                                                                           | `approval.expired`, plan `within`                                                                                        |                                                                                                                              |
| budget                  | `The {envelope} {field} budget is reached: {spent} spent of its {limit} limit. The run waits for a person to raise the limit or stop it.`                             | `run.parked` with reason `budget`                                                                                        |                                                                                                                              |
| raised                  | `{Who} raised the {envelope} {field} limit from {old} to {new}. The run goes on.` or `{Who} stopped the run at its {envelope} budget.`                                | `budget.raised`, `budget.stopped` with `by`                                                                              |                                                                                                                              |
| skipped                 | `Not needed: {approval.skipped.reason}, so {approvers} are not asked.`                                                                                                | `approval.skipped.reason`, plan `approvers`                                                                              | Not needed: order total is not over 1000, so the support lead and finance are not asked.                                     |
| wait                    | `Waits {for}{, shortened on this test run}. Sped up here.`                                                                                                            | `wait.started.for`, `.shortened`                                                                                         | Waits 10 minutes, shortened on this test run. Sped up here.                                                                  |
| write, done             | `{title}: {summary}. A guarded change: it can only send what was approved, at most {retry.tries} tries.`                                                              | `STEP_FINISHED.output`, plan `approval`, `retry.tries`                                                                   | Issue the refund: 120 EUR, reference re_8Qz. A guarded change: …                                                             |
| write, failed           | `{title}: it failed, {error}. A guarded change: …`                                                                                                                    | `STEP_FINISHED.error`                                                                                                    |                                                                                                                              |
| fallback                | `It did not work ({error}), so the fallback takes over: {fallback title}. {summary}.`                                                                                 | `fallback.used`, the fallback's `STEP_FINISHED`                                                                          | It did not work (payments service unavailable), so the fallback takes over: queue a manual refund. 120 EUR, reference mq_41. |
| notify                  | `{title} in {to}: “{preview}”.`                                                                                                                                       | `notify.sent`                                                                                                            | Tell the team in #support: “Refunded 120 EUR on order 1042”.                                                                 |
| finish, completed       | `Refunded {result.amount}. {n} person approved / No person was needed. Cost {cost}, and the real run took {durationMs}.`                                              | `RUN_FINISHED`                                                                                                           | Refunded 120 EUR. 1 person approved. Cost 0.0035 EUR, and the real run took 63 seconds.                                      |
| finish, stopped         | `Stopped at the {approval/check}: {reason}. Nothing was changed. Cost {cost}, and the real run took {durationMs}.`                                                    | `RUN_FINISHED.stoppedBy`, the step's `error`                                                                             | Stopped at the approval: declined by the support lead. …                                                                     |
| credits                 | `Built by the {owner.team} team: {designed in}. Built with Baori.`                                                                                                    | `owner.team` from agent.yaml; _designed in_ read from the plan: sub-agents, approvals, checks, guarded writes, fallbacks | Built by the support team: a fraud check, two approvals, two checks, a guarded refund, two fallbacks. Built with Baori.      |

### Small word rules

- Roles: `support-lead` → "the support lead"; a single word such as `finance` stays as it is.
- People: an approver's address `sara@acme.example` → "Sara".
- Durations: `2d` → "2 days"; `10m` → "10 minutes".
- Money: a number with a currency → "1,250 EUR" (en-GB grouping).
- Summaries read fields by name: `name`; `id` with `total` → "order 1042"; `total`/`amount` with `currency`; `status`; `since` → "customer since 2023"; `count` → "0 recent refunds"; `reason`; `reference`.
- Real durations: under 10 s with one decimal, under 2 minutes in whole seconds, then minutes, hours, days.

### Masking for live runs (sketch)

The proof of concept shows real values because every run is on fakes. For a live run the same templates would mask by the plan's `dataClass`: a `personal` value becomes its kind ("the customer", "the customer's email"), a `secret` value is never shown. The plan already marks `customer.name` and `email` as `personal`, so the rule needs no new data, only a switch in the caption writer.

## Chapters

| Chapter    | Proposed by                                                        |
| ---------- | ------------------------------------------------------------------ |
| Understand | the entry; an AI step before any decision                          |
| Gather     | a parallel group; a read tool                                      |
| Check      | a sub-agent and its inside; a code step                            |
| Decide     | an approval: asked, answered, skipped or expired                   |
| Decide     | a run waiting at its budget, and the raise or stop that answers it |
| Act        | a wait; a write; a fallback                                        |
| Tell       | a notify; an AI step after the decision                            |
| (none)     | a gate takes the chapter of what came before it                    |

The story never goes back to an earlier chapter. Title, Result and Credits frame the six.

## Stamps

| Beat             | Stamp                                                 | Colour          |
| ---------------- | ----------------------------------------------------- | --------------- |
| AI, short answer | the answer ("refund")                                 | water           |
| AI, untrusted    | "untrusted text", dashed                              | sindoor         |
| AI, long text    | "reply written"                                       | water           |
| parallel         | each branch's name or money                           | plain           |
| surface          | "looks clean" or "fraud risk"                         | water / sindoor |
| gate, stopped    | "to fraud team"                                       | marigold        |
| answer           | "approved · 120 EUR · Sara" / "declined by Sara"      | marigold        |
| expired          | "no answer in time"                                   | marigold        |
| raised           | "limit raised to {new} · {Who}" or "stopped by {Who}" | marigold        |
| write            | "refunded 120 EUR"                                    | water           |
| fallback         | "manual refund queued"                                | marigold        |
| notify           | "#support told"                                       | plain           |

Every stamp is a word; colour is never the only signal.
