# The guard command: API

The HTTP API of `guard serve`, from `runtime/internal/server`. Flags and behaviour are in [technical.md](technical.md).

## Request checks

These apply before any endpoint, in this order. An error answers `{"error": "<sentence>"}`.

| Check | Applies to | Answer |
| --- | --- | --- |
| `Host` is loopback, unless `--allow-remote` | every method | 403 |
| Not a cross-origin browser request | POST (`http.CrossOriginProtection` lets GET through) | 403 |
| Content type is `application/json` | POST | 415 |
| A key as `Authorization: Bearer <key>` | every `/api/` route, and the http and mcp ways in of `entries.json` | 401 for no key or a wrong or expired one, 403 for a key without the permission, one plain sentence that never says which part failed |
| Under the route's `rateLimit`, a token bucket per caller per route with its `burst` | ways in with a rate limit; a webhook counts per source | 429 with `Retry-After`, the time to the next token; 503 with a plain reason when the store does not answer |
| A signature that verifies under the route's connection, its timestamp within 5 minutes | `POST /webhooks/<source>` | 401 with one sentence; 503 naming the env key when the signing secret is not set |
| An `Idempotency-Key` (http) or delivery id (webhook) seen within the repeat window | http ways in sending the header, and every webhook | 202 with the first run id and `Idempotent-Replayed: true`; 422 when the body differs; 409 while another guard of the store starts that run; 503 with a plain reason when the store does not answer |

Request bodies are at most 1 MiB, and unknown fields are refused with 400. Keys are read from `.baori/keys.json`, see [keys](../../../../instructions/keys/README.md). `DEV_KEY` passes in fakes mode only, and only from a loopback connection. `POST /api/approvals/{id}` from a connection that is not loopback is refused with 403 whatever key it carries, and nothing is recorded, until approvers can sign in. No key is accepted only from a loopback connection on a route marked `.public()`. With `--allow-remote`, `guard serve` refuses to start while `entries.json` holds an open route, since a proxy on this machine makes outside callers look local. A reload or a swap that brings one in answers 422 and keeps the previous plans and routes. The sentences are in the [error catalog](../../error-catalog.md).

## Endpoints

| Endpoint | Does | Answers |
| --- | --- | --- |
| `POST /webhooks/{source}` | A signed delivery for the agent its webhook route names: verified over the raw body, its id required, its body checked against the agent's input (422 naming the field), started as `webhook:<source>`. A Slack `url_verification` is answered with its challenge. See [webhooks](../../../../instructions/webhooks/README.md) | 200, 202, 400, 401, 404, 422, 429, 503 |
| `GET /` | The built view from `--view`, with a self-only `Content-Security-Policy` including `frame-ancestors 'none'`, `X-Frame-Options: DENY` and `Cache-Control: no-cache`. With no bundle, one sentence naming `npm run build` | 200, 503 |
| `GET /assets/{file}` | A hashed file of the bundle, cached long. A path leaving the folder, an encoded separator or a symlink out is refused in a sentence, and a folder lists nothing | 200, 400, 404 |
| `GET /api/agents/{agent}` | The entry with `module` and `digest`, `refused` when it has one, `samples` from `--samples`, and `plan` as the bytes of the file | 200, 404 |
| `GET /api/runs` | The newest 100 runs, newest first, each with `id`, `agent`, `state`, `created`, `durationMs`, `spend`, `currency` and `pendingApprovals`, totalled from the run's events, and `actor`, who started it (`kind` of `api-key`, `system`, `none` or `dev`, and `name` when there is one), with `reason` when a skipped scheduled time started nothing. Only runs of agents the key may reach are listed | 200 |
| `GET /api/workers` | Each worker's `generation`, `address`, whether it is `current` and its `liveRuns`, for `baori dev` to retire one | 200 |
| `GET /api/agents` | Gives `mode` and `allowRemote` and lists the loaded plans, each with `module` and `digest`, the sha256 hex of the file's bytes; a plan that will not run carries `refused` with the reason, under the agent name it declares or else its file name; with live models it gives `models: "live"`, and a guard in live mode gives `reach`, each tool a live run calls with the hosts it reaches (`{tool, hosts}`), never a key | 200 |
| `POST /api/reload` | Reads the plans directory again, checks each file as at start-up, then lists. A file refused now replaces its earlier good version and blocks only that agent; runs already started are not affected, see [technical.md](technical.md) | 200, also when a plan is refused; an error, with no plan valid, when the guard's embedded schema does not compile; 422 for an open route on a guard started with `--allow-remote`, keeping the previous routes |
| `POST /api/reload` with `{worker, digests}` | A swap. The connection and the worker address must be loopback, and the plan files must match `digests`, or it refuses in a sentence and changes nothing. On acceptance plans and worker change together under one lock, and a run keeps the worker it started on (`Run.Worker`). A plan file the guard refuses, such as a second file for one agent, is named in the 409's sentence; a file name starting with a dot is not a plan | 200 `{generation}`, 400, 403, 409, 422 for an open route on a guard started with `--allow-remote` |
| `POST /api/runs` | `agent`, `input`, optional `threadId`; starts a run with a key that may run the agent. The guard decides the way in and records the key as the actor | 202 `{runId}`; 400 bad input; 401 or 403 for the key; 403 for an agent with no http or mcp route; 404 unknown agent; 422 refused plan, including a file that cannot be read as a plan (`the plan does not match the contract: it is not valid JSON: ...`) |
| `GET /api/runs/{id}` | Also gives `plan`, the plan the run started on. The run and its step results. A result carries `cutOff` when the step was ended only by its group's cancel, including a retry that cancel interrupted and a sub-agent cancelled at its output, or kept from starting by a sibling, and `binding` with `skipped` for what a skipped approval recorded | 200, 404 |
| `GET /api/runs/{id}/events` | The SSE stream, see [technical.md](technical.md). It also carries `model.text` frames live, with no `id` line, after the stored events of each read, and one catch-up `model.text` per streaming step on connect. The `shows` of `approval.requested` can carry `baori.failedSteps`, a list of `{path, error}`, when the approval was asked because a false was not trusted after a step in the run failed, and `baori.falseNotTrusted`, one sentence, when the guard could not rely on the false by the check in the plan. `expiresAt` on that event is in milliseconds | 200, 400 bad `from`, 404 |
| `GET /api/approvals` | `{approvals}`, the pending approvals. `expiresAt`, as an RFC 3339 string, is present when the approval has a `within`, and `falseNotTrusted`, one sentence, when the guard asked though the worker's condition answered false. Each carries `revision`, the revision of its current values, and `agreed` once an approved change has been kept; `agreed` laid over `proposed` gives the current values. `failedSteps`, a list of `{path, error}`, is present when a false was not trusted because a step in the run failed; it is outside `shows`, `proposed` and the digest, and absent otherwise | 200 |
| `POST /api/approvals/{id}` | `decision` (`approved` or `declined`), `by`, `revision` from `GET /api/approvals`, optional `slot`, `change`, `comment`, `via` | 200 the approval, with `reopened` when the answer voided earlier ones and `failedSteps` as in `GET /api/approvals`; 400 for a missing `revision`, a bad slot, a field that may not change, or a change outside its limit: a number above the proposed value or below zero, text in place of a number held as text that will not parse or is outside the same limits, or text with a digit in it over a null, absent, object or list value, see [technical.md](technical.md); 403 when the name `by` gives has no open slot for it or its roles in `.baori/approvers.json`, or is the run's starter, recorded as `approval.answer_refused` with the channel and the name; 404; 409 already answered or a stale `revision`, with nothing recorded, or an answer at or after the deadline, approve or decline, with the sentence `approval <id>: the time to answer ran out at <RFC 3339 UTC>, and the run stopped`, which wins over a stale `revision` or a raised amount |
| `GET /api/parked` | The unknown writes of parked runs, including a run parked by a refused retry: run, step, tool, operation id, key, what is unknown, and `needs`, the fields the step's output schema requires when the write is settled as happened | 200 |
| `POST /api/parked/{id}` | `{id}` is the run id; requires `operationId`, `happened`, `by`; a write settled as happened whose step has `needs` also requires `output`, checked against the output schema | 200 `{operationId, status}`; 400 when one is missing, or with "the settlement does not give the write's output" naming the missing or wrong fields; 404; 409 for a write the run is not parked on, including a repeat |
| `POST /api/runs/{id}/budget` | `{id}` is a run parked at its budget; requires `by` and either `raise` (the new limit) or `stop: true` | 200 `{runId, stopped}`; 400 for neither or both, or a raise not above the spend so far or above `park.most`; 404; 409 when the run already moved on |
| `POST /api/events` | `name`, optional `source`, `runId`, `payload`; delivers an outside event | 200 `{delivered}`; 403 unless the connection is from loopback |
| `GET /api/outbox` | The local outbox | 200 |

## Sign-in pages

A guard that keeps sign-ins (live with `BAORI_MEMORY_KEY` and a durable store, or on fakes) serves its sign-in pages outside the front door, each `no-store`, refusing framing and rate limited per tenant and source. The redirect address is `<console>/sign-in/back`, from `--console` alone. See [the sign-in page](../../../../instructions/connectors/sign-in.md).

| Route | Answer |
| --- | --- |
| `GET /sign-in/start?link=<link>` | The start page: the connection, the tool, what Baori may read, a sign-in button and a withdraw button; 410 for a used or expired link |
| `POST /sign-in/start` | Takes the link once and sends the browser to the vendor, or on fakes straight back |
| `GET /sign-in/back` | Finishes the sign-in and names the outcome in plain words |
| `POST /sign-in/withdraw` | Withdraws the sign-in of the link's own person |
| `GET /sign-in/picker` | The Drive Picker page, once, for the person who signed in a moment before |

`guard store sign-in <link|state|states|list|counts|withdraw|keep>` prints one JSON line for the CLI: a sign-in link, the state of one or every connection, a page of who is signed in, the count of people per connection, a withdrawal, or a test refresh token kept sealed for the ruled opt-in live tests.
