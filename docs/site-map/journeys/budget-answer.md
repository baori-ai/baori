# Journey: a person answers a run that reached its budget

Actor: a person at the console whose name the guard takes for this agent.

| Step | Where       | What happens                                                                                                                                | Guarded by                                     |
| ---- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------- |
| 1    | the guard   | the next call would pass the limit, so the run parks before it with a reason code, a sentence and an estimate of what is left               | `runtime/internal/engine/estimate_test.go`     |
| 2    | the console | the card names the budget reached, the spend, the limit, the most the author allowed and what the rest would cost, or why nobody knows      | `packages/view/test/budget-park.test.ts`       |
| 3    | the console | three answers stand in order: Raise the limit, Finish this step, and Stop                                                                   | `packages/view/test/page-parked-needs.test.ts` |
| 4    | the guard   | a raise sets a new limit up to the most, and the run goes on                                                                                | `runtime/internal/engine/park_test.go`         |
| 5    | the guard   | a finish runs the parked step alone, in a loop that one item, and then ends the run as stopped; when it was the last step the run completes | `runtime/internal/engine/finish_step_test.go`  |
| 6    | the guard   | a stop ends the run with nothing more spent                                                                                                 | `runtime/internal/server/approvals_test.go`    |
| 7    | the console | the story, the receipt and the card name who answered                                                                                       | `packages/view/test/budget-park.test.ts`       |

## Refusals

| When                                                   | What the person reads                          | Guarded by                                    |
| ------------------------------------------------------ | ---------------------------------------------- | --------------------------------------------- |
| a limit that is no number, or is not higher            | a message under the field, and nothing is sent | `packages/view/test/budget-card.test.ts`      |
| the worst case of the step does not fit under the most | the finish is refused and the run stays parked | `runtime/internal/engine/finish_step_test.go` |
| the most is spent already                              | Finish is off and says why; the other two stay | `packages/view/test/budget-park.test.ts`      |
| the run moved on meanwhile                             | the guard's refusal stands on the open card    | `packages/view/test/budget-card.test.ts`      |

A run parked for another reason shows no Finish. A run that also has a sent write with no answer does not end at the stop: it waits under Needs you until a person says whether the write happened, and then ends as stopped (`runtime/internal/engine/open_write_early_test.go`). An answer never starts a second run and never changes the limits on record, but for a raise.
