# The hand-written refund example: technical

**Files:** `packages/contract/examples/refund/`

| File                   | What                                                                       | Checked by                          |
| ---------------------- | -------------------------------------------------------------------------- | ----------------------------------- |
| `agent.yaml`           | The manifest                                                               | `checkManifest`                     |
| `plan.json`            | The compiled plan, the compiler's target (RL-5511)                         | `checkPlan`                         |
| `events.jsonl`         | One run in fakes mode, run id `run_01JX3K0`, ticket 4812                   | `checkEvent` per line               |
| `events-expired.jsonl` | The same refund left unanswered until `approval.expired`, ending `stopped` | `checkEvent` per line               |
| `APPENDIX.md`          | A prose copy of the three files                                            | nothing; out of date, see tech debt |

## The plan's steps

| id              | kind     | title                                                                         |
| --------------- | -------- | ----------------------------------------------------------------------------- |
| `type`          | ai       | Classify the ticket                                                           |
| `unlessType`    | gate     | Stop unless type is refund, otherwise hand it to support                      |
| `lookups`       | parallel | Look up the order and customer, if you can                                    |
| `fraud`         | agent    | Check for fraud                                                               |
| `unlessFraudOk` | gate     | Stop unless it looks clean, otherwise hand it to fraud team                   |
| `largeRefund`   | approval | When order total is over 100, support lead approves within 2 days             |
| `fourEyes`      | approval | When order total is over 1000, support lead and finance approve within 2 days |
| `wait`          | wait     | Wait 10 minutes                                                               |
| `refund`        | tool     | Issue the refund, 2 tries, or queue a manual refund                           |
| `reply`         | ai       | Draft the reply, or use the template reply                                    |
| `refundIssued`  | notify   | Tell the team                                                                 |

## Tests (`test/examples.test.ts`)

1. The plan is a valid plan.
2. The manifest is a valid manifest.
3. Every event line is valid, there are more than 40, and `seq` runs 1, 2, 3 without gaps.
4. The plan uses only what the manifest declares: every `tool`, `ai` step, sub-`agent` and `approval` id is in `agent.yaml`. Steps inside `fraud.` are skipped, since the sub-agent has its own manifest.
5. A plan with an undeclared field (`modle`) is refused with a problem at `/steps/0`.
6. Every title in the event log is its step's title in the plan.
7. Every line of `events-expired.jsonl` is valid, `seq` has no gaps, it holds one `approval.expired` and it ends `stopped`.

## The example and the real stream

`largeRefund` and `fourEyes` carry a `condition.check`. `test/worker-stream-shape.ts` compares `events.jsonl` to the stream of a real run by type, custom name, step path, step kind, status and order. Data values, show keys and `via` are not compared. Order is free only between the two lookups children. The tolerated differences, each an exact count at a named step, are: `data.flow` once on `type` in the example only; the four tool call events of `fraud.history` in the real stream only; `approval.bound` once on `largeRefund` in the real stream only. TD-01M6NTKT6T0PN4SD5H3MPKFKV9 clears these before the living view work.

## Changing the example

A change to any of the three files ships with the matching schema change, if any, and passes the tests. A change to `plan.json` changes what the compiler must produce.
