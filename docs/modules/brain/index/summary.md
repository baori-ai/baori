# Brain

**State:** built: the picture, its inputs, the stuck and unhandled rules, the See board and the three read-only agents of the pilot. The free and paid split (H-8) and the public "Baori runs Baori" page (H-9) are deferred. **Code:** `runtime/internal/brain` (`picture`, `rules`, `inputs`, `tools`, `board`), `runtime/internal/store/sqlstore/picturetable`, `packages/brain` (the Brain agents and the tool declarations), `examples/pilot-brain/agents` (`intake`, `watch`, `brief`) and `packages/view/src/components/brain` (the board). The design is Phase H, section H3, of [the remaining build](../../../design/remaining-build.md). The store tables are in [the store instructions](../../../instructions/store/README.md), section Learning, versions and the picture (version 14).

## What it is for

The picture is what the Brain holds as data: every thing the business cares about and where it stands. Each thing has a specific `kind`, belongs to one of eight groups (market, offer, customers, work, money, people, numbers, rules), has keys in each connected tool, a holder and a `since`. A log of every happening sits beside the things. A thing with a holder and an old `since` is stuck and flagged once; a happening with no agent to handle it is counted, and that count tells Momo which agent is missing. Two things found to be the same are linked and flagged for a person, never joined. Personal keys are keyed digests, derived per tenant from the memory key, so the picture never holds a personal value in the clear.

## What exists today

| Part                                | Where it is proven                                                                                                                     |
| ----------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| Filing and intake                   | `runtime/internal/brain/picture/intake_test.go`, `runtime/internal/brain/inputs/inputs_test.go`                                        |
| Stuck and unhandled rules           | `runtime/internal/brain/rules/stuck_test.go`, `runtime/internal/brain/rules/unhandled_test.go`                                         |
| The See board and its status        | `runtime/internal/brain/board/board_test.go`, `runtime/internal/brain/board/status_test.go`, `packages/view/test/brain-board.test.tsx` |
| The tools on the `baori` connection | `runtime/internal/builtin/builtin_test.go`, `runtime/internal/brain/tools/tools_test.go`                                               |
| The pilot agents                    | `packages/brain/test/brain-agents.test.ts`                                                                                             |

The journey is [a person looks at the Business Brain's See board](../../../site-map/journeys/brain-see-board.md). The board JSON and the tool names are in [the Brain instructions](../../../instructions/brain/README.md).

On AWS the See board stops reading while an emergency stop holds the console to its controls (`packages/view/src/data/hold/stop-hold.ts`).

## Where it meets the other modules

- [The guard](../../guard/index/summary.md) runs the Brain's tools on the built-in `baori` connection and holds the run database that keeps the picture.
- [The learning module](../../learning/index/summary.md) reads the count of unhandled happenings.
- Egret sees only codes, numbers, identifiers and timestamps: the status of the picture, never a thing or a happening.

**Phase I (27 November 2026):** the pilot project lives in `examples/pilot-brain/agents` (AF-D165).

Change 01M99A06WQKJFJACHJSSXE0XX1 (8 December 2026, swappable cryptography): the picture keys now come from the crypto jobs instead of direct cipher calls. No behaviour change.
