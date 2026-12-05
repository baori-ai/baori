# The view: API

The view has no API of its own: no server, no exported function for a program to call. It is a client of the guard. This page says which routes it uses and how. What each route accepts and answers stays on [the guard's API page](../../../guard/features/guard-command/api.md), and that page wins if the two ever differ.

All of it goes through `packages/view/src/data/api.ts`, `controls-api.ts`, `sse.ts` and `fetch-source.ts`, the only files with `fetch` and `EventSource`. The page is served by the guard, so every address is on the same origin. Every call sends the page's one key as `Authorization: Bearer`, and the event stream is read with `fetch` so it can send it too. The key starts as `DEV_KEY`, which a fakes guard accepts. When the guard refuses it, the page forgets it and asks once for another in the key form, holding it in `sessionStorage` for the tab only, never `localStorage`, a cookie or the URL.

## What it reads

| Route                       | The view uses it for                                                                                                                         |
| --------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/agents`           | The rail, the mode and `allowRemote`, on the two-second poll                                                                                 |
| `GET /api/agents/{agent}`   | The plan and the samples of one agent, fetched when its digest changes, and read again at Play for its samples alone                         |
| `GET /api/runs`             | The run list, on the poll, with each run's actor. Its count for the agent also picks the next sample                                         |
| `GET /api/runs/{id}`        | The run and the plan it started on, when a run is selected                                                                                   |
| `GET /api/runs/{id}/events` | The one live stream, for the selected run. It closes on `RUN_FINISHED` and `RUN_ERROR`, and when the guard goes it retries from the last seq |
| `GET /api/approvals`        | The pending approvals, with the `revision` an answer has to name                                                                             |
| `GET /api/parked`           | The writes a person can settle                                                                                                               |
| `GET /api/controls`         | The control in force, the B7 table, the records and the held runs, every 5 seconds                                                           |
| `GET /api/runs?{filters}`   | Run history: one page of runs for the agent, status, error code and time filters, with a cursor for the next page                            |
| `GET /api/runs/codes`       | Run history: the error codes seen on runs, with their counts and descriptions                                                                |
| `GET /api/learning/learned` | What Momo learned: the learned entries, page by page; a change goes through `/api/learning/learned/{id}` behind step-up                      |
| `GET /api/brain/board`      | Controls: Stuck or unhandled, every 30 seconds while the page shows, and nothing when the guard has no board route                           |

## What it writes

| Route                      | Body the view sends                                                                                                                                                                                                                                                                                                     |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `POST /api/runs`           | `agent`, and the next sample as `input`                                                                                                                                                                                                                                                                                 |
| `POST /api/approvals/{id}` | `decision`, `revision`, `change` when a value changed (a dotted `canChange` name such as `message.subject` is read from the nested proposed value and sent back under the same dotted key), `comment` when one was typed, trimmed, `by`, the name the person typed as `.baori/approvers.json` has it, and `via: "view"` |
| `POST /api/parked/{id}`    | `operationId`, `happened` and the fixed `by: "local developer"`                                                                                                                                                                                                                                                         |
| `POST /api/controls/...`   | A move, or `held/release` and `held/cancel`, with the `revision` read, the optional `reason` and the chosen `runs`                                                                                                                                                                                                      |

`by` is wording, not a verified person: the guard looks an approval answer's name up in `.baori/approvers.json`, and the view keeps the name in `sessionStorage` for the tab.

It never calls `POST /api/reload`, `POST /api/events`, `GET /api/workers` or `GET /api/outbox`. Reloading plans and swapping workers belong to `baori dev`.

## Refusals

A refused call shows the `error` sentence of the guard's answer. The card does not send one answer twice: a value the guard refused with a 4xx shows that sentence again, until `Read the values again` forgets it, and an answer met with a 5xx or no answer can be sent again. An answer with no sentence reads `The guard answered <status> and gave no sentence.`, and no answer at all reads `The guard is not answering. Is baori dev still running?`.

A refusal whose body names `signIn` asks for a fresh sign-in for a high-risk answer. The card then shows the re-confirmation prompt in place of the refusal: focus moves to it, the refusal is announced, and it offers `Sign in again` and `Not now`, which gives focus back to the card. The prompt names each state: waiting for sign-in, answer not sent with the approval still open (cancelled or failed), a sign-in too old with a fresh one asked, and, back from the sign-in, the same pending card asking for approve or decline again. Such a refusal is not kept, so the same answer can be sent after signing in. An answer given signed in shows who answered, as the name and the verified person, and when.

A fifth Play on the demo is not refused here: `POST /api/runs` starts it. The guard fails the run at the refund, and the teaching line arrives in the event stream. See [the limits](technical.md#limits).
