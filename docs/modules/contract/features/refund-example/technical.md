# The hand-written refund example: technical

**Files:** `packages/contract/examples/refund/`

| File | What | Checked by |
| --- | --- | --- |
| `agent.yaml` | The manifest | `checkManifest` |
| `plan.json` | The compiled plan, the compiler's target (RL-5511) | `checkPlan` |
| `events.jsonl` | One run in fakes mode, run id `run_01JX3K0`, ticket 4812 | `checkEvent` per line |
| `APPENDIX.md` | A prose copy of the three files | nothing; out of date, see tech debt |

## The plan's steps

| id | kind | title |
| --- | --- | --- |
| `type` | ai | Classify the ticket |
| `unlessType` | gate | Stop unless the type is refund |
| `lookups` | parallel | Look up the order and the customer |
| `fraud` | agent | Check for fraud |
| `unlessFraudOk` | gate | Stop unless it looks clean |
| `largeRefund` | approval | Over 100 EUR: the support lead approves, within 2 days |
| `fourEyes` | approval | Over 1000 EUR: two people approve, within 2 days |
| `coolOff` | wait | Wait 10 minutes |
| `refund` | tool | Issue the refund, two tries, or fall back to a manual refund |
| `reply` | ai | Draft the reply, or use the template |
| `tellTeam` | notify | Tell the team |

## Tests (`test/examples.test.ts`)

1. The plan is a valid plan.
2. The manifest is a valid manifest.
3. Every event line is valid, there are more than 40, and `seq` runs 1, 2, 3 without gaps.
4. The plan uses only what the manifest declares: every `tool`, `ai` step, sub-`agent` and `approval` id is in `agent.yaml`. Steps inside `fraud.` are skipped, since the sub-agent has its own manifest.
5. A plan with an undeclared field (`modle`) is refused with a problem at `/steps/0`.

## Changing the example

A change to any of the three files ships with the matching schema change, if any, and passes the tests. A change to `plan.json` changes what the compiler must produce.
