# Journey: a person answers what an agent waits on, from Needs you

Actor: a person at the console. Needs you gathers every question the agents wait on in one list; it makes no read of its own.

| Step | Where       | What happens                                                                                                                                            | Guarded by                                                                              |
| ---- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| 1    | the console | the sidebar's Needs you link carries a badge with the count; `#needs` opens the page with its title and one sentence                                    | `packages/view/test/page-needs.test.ts`                                                 |
| 2    | the console | the list holds open approvals (a lesson approval told apart), writes that may have happened and runs parked at their budget, built from the app's polls | `packages/view/test/needs-items.test.ts`                                                |
| 3    | the console | picking a question selects its run, so the answer card, step-up and reconfirm are the Living view's own; an answer goes only to the question shown      | `packages/view/test/page-needs.test.ts`, `packages/view/test/page-parked-needs.test.ts` |
| 4    | the console | after yes or no the outcome shows, focus moves to it, the badge drops and Watch opens the run in the Living view                                        | `packages/view/test/page-needs.test.ts`                                                 |
| 5    | the guard   | a refusal keeps the question and the badge, with the guard's sentence                                                                                   | `packages/view/test/page-needs.test.ts`                                                 |
| 6    | the console | a question answered elsewhere is dropped with one plain sentence, never shown as done; with nothing waiting, the napping Bao shows with one sentence    | `packages/view/test/page-needs.test.ts`                                                 |

The reads are the lists the console already polls: `GET /api/approvals`, `GET /api/parked` and `GET /api/runs` (see [the view's API](../../modules/living-view/features/view/api.md)).
