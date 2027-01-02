# Storyboard recordings

The event streams behind the tables of [the storyboard](../../../../docs/design/living-view-journey/storyboard.md), copied byte for byte from the journey proof of concept's `data/` folder (`/Users/haider.lasani/Desktop/projects/baori/baori-ux-poc`, which is reference only and never edited). Each was written by hand from the recorded refund run, to show one branch of the story:

| File                     | Storyboard table                       |
| ------------------------ | -------------------------------------- |
| `events-approved.jsonl`  | Approved as asked (the Approve branch) |
| `events-declined.jsonl`  | Declined (the Decline branch)          |
| `events-small.jsonl`     | A normal refund                        |
| `events-four-eyes.jsonl` | Over 1,000 needs two people            |
| `events-fraud.jsonl`     | Fraud is caught                        |
| `events-fallback.jsonl`  | A tool fails, the fallback takes over  |
| `events-untrusted.jsonl` | An untrusted ticket                    |

Two more were recorded from a real guard and worker on fakes on 1 January 2027, with made-up data and no model key, and written down as the guard sent them:

| File                     | Run                                                                                         |
| ------------------------ | ------------------------------------------------------------------------------------------- |
| `run-refund-full.jsonl`  | The refund of order `A-1001`, approved by `sara`, with its small agent `fraud-check` inside |
| `run-nightly-loop.jsonl` | The Nightly report, a loop over five orders                                                 |

The two recorded runs, the main story and the expired branch, stay with the contract's example in `packages/contract/examples/refund/`. `story-storyboard.test.ts` builds every table's story from the example plan and its stream and holds each row.
