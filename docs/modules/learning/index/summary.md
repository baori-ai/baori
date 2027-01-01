# Learning

**State:** built: the learning hooks (free, in Baori) and Momo, the learner (paid; its package moved to a private repository, AF-D151, so `packages/momo` is gone from this repository). **Code:** `runtime/internal/hooks` (the hooks layer over memory and knowledge), `runtime/internal/learning` (signals, cases, lessons, fleet review, apply, rewrite, replay, inbox, brief, tickets, health, licence, switch), `runtime/internal/knowledge/home` (a connection as the home of a knowledge set), `runtime/internal/approvers` (the `approve-lessons` right) and `packages/view/src/components/learning` (the learned list and the lesson evidence). The design is [the learning loop](../../../design/learning-loop.md) and Phase H of [the remaining build](../../../design/remaining-build.md). The store tables are in [the store instructions](../../../instructions/store/README.md), section Learning, versions and the picture (version 14).

## What it is for

Memory and knowledge entries can be learned: an entry records where it came from (a run, a person or learned), the lesson's evidence and who approved it. A learned entry can be waiting, and no agent can read a waiting entry until a person approves it. Entries have versions, and one step of undo needs a fresh step-up confirmation. Momo reads each agent's finished runs, turns surprises into lessons with their evidence, and a person approves each one in the console's one approval inbox. A lesson that changes what an agent knows goes live at once when the checks pass; a lesson that changes the agent leaves only as a ticket with a brief. Nothing applies itself, and a lesson never names or ranks a person.

## What exists today

| Part                          | Where it is proven                                                                                        |
| ----------------------------- | --------------------------------------------------------------------------------------------------------- |
| Origin, waiting, versions     | `runtime/internal/hooks/waiting_test.go`, `runtime/internal/store/sqlstore/versiontable/versions_test.go` |
| A connection as a home        | `runtime/internal/knowledge/home/home_test.go`                                                            |
| Signals, cases, fleet review  | `runtime/internal/learning/signals/signals_test.go`, `runtime/internal/learning/fleet/review_test.go`     |
| The inbox and who may answer  | `runtime/internal/learning/inbox/inbox_test.go`, `runtime/internal/approvers/lessons_test.go`             |
| Apply, rewrite guards, replay | `runtime/internal/learning/apply/apply_test.go`, `runtime/internal/learning/rewrite/summary_test.go`      |
| Tickets                       | `runtime/internal/learning/tickets/tickets_test.go`                                                       |
| Weekly health report, switch  | `runtime/internal/learning/health/health_test.go`, `runtime/internal/learning/switch/switch_test.go`      |

On the page What Momo learned, a person marked `personalData: true` corrects a remembered text after confirming it is them (`packages/view/src/components/learning/correct`, proven in `packages/view/test/page-correct-record.test.ts`). When the record changed meanwhile, nothing is corrected and the newer text is shown.

The journey is [Momo proposes a lesson and a person answers it](../../../site-map/journeys/momo-proposals.md).

## Where it meets the other modules

- [The knowledge module](../../knowledge/index/summary.md) holds the sets a learned entry is written into; the home of a set is the run database unless `config/knowledge.ts` names a connection that declares `documentHome`.
- [The guard](../../guard/index/summary.md) holds the run database, the front door, step-up and the approval inbox that carries proposals.
- [The Business Brain](../../brain/index/summary.md) tells Momo which agent is missing, by the count of happenings no agent handles.

Deferred: Momo's price and plans (M-8). Open: the trademark check on "Momo" before any public use (M-11).

Change 01M985KK65DZ04KQKHY6E2M1X5 (7 December 2026): the licence reader takes licences from the sync reply and keeps a `.clock` file in the licence folder, so a store agent's licence runs on one clock. A wrong future time, read any number of times, moves the clock at most 31 days past its anchor (its first time, each time it reads within 31 days of the anchor, and each newer licence's issue time, never ahead of the clock). The clock comes back by itself once the system time is right, and a newer signed licence from Egret also mends a wrong future time. A clock set back never reads earlier than the anchor and keeps moving on at real speed, timed on the process's monotonic clock, so a licence still ends on time and is never revived. Momo's shell is in its private repository.

Change 01M99A06WQKJFJACHJSSXE0XX1 (8 December 2026, swappable cryptography): licence checks now go through the crypto jobs instead of direct cipher calls, and the replay overlay supports the memory store's new re-lock scan and its re-keying puts, so a trial run sees the same records the sweep leaves.
