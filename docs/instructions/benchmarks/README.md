# Benchmarks

Targets come from `docs/requirements.md` (sections 12 and 14). Measured values are what the repository does today; a target with no measurement has nothing to measure yet.

## Setup and speed

| Benchmark                                | Target                                          | Measured (3 Nov 2026)                   |
| ---------------------------------------- | ----------------------------------------------- | --------------------------------------- |
| `npm run dev` to the first step starting | under 60 seconds (expected a few seconds)       | not measurable: `baori dev` not written |
| Recompile and redraw after a save        | within 1 second                                 | not measurable                          |
| Fresh install                            | within 3 minutes                                | not measured                            |
| Live after `ship`                        | within 15 minutes, first output 5 minutes later | not measurable                          |
| Contract test suite                      | stays fast enough to run on every edit          | 5 tests, about 0.3 s                    |

## Cost

| Benchmark                                      | Target                                                              |
| ---------------------------------------------- | ------------------------------------------------------------------- |
| A plain-code step                              | 0.00 per run                                                        |
| Drawing, redrawing and playing the living view | zero tokens                                                         |
| Replay and fakes runs                          | zero tokens                                                         |
| Release gate                                   | a cost rise over 20 percent without a quality gain blocks a release |

## Quality

| Benchmark                 | Target                                                                          |
| ------------------------- | ------------------------------------------------------------------------------- |
| Reliability by risk level | pass^3 at 0.8 (low), 0.9 (medium), 0.95 (high)                                  |
| Chat routing              | at least 95 percent right                                                       |
| Output shape              | 100 percent valid after repair                                                  |
| Guard attack set          | passes on every release                                                         |
| Honesty test              | compiled refund plan identical to `packages/contract/examples/refund/plan.json` |

## Visual debt

A build warning when a flow has more than 15 main steps or more than 5 side by side. It counts steps, not rows of code.
