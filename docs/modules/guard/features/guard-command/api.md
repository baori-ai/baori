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
| Under the route's `rateLimit`, a fixed window per key | ways in with a rate limit | 429 with when to retry |

Request bodies are at most 1 MiB, and unknown fields are refused with 400. Keys are read from `.baori/keys.json`, see [keys](../../../../instructions/keys/README.md). `DEV_KEY` passes in fakes mode only. No key is accepted only from a loopback connection on a route marked `.public()`. With `--allow-remote`, `guard serve` refuses to start while `entries.json` holds an open route, since a proxy on this machine makes outside callers look local. A reload or a swap that brings one in answers 422 and keeps the previous plans and routes. The sentences are in the [error catalog](../../error-catalog.md).

## Endpoints

| Endpoint | Does | Answers |
| --- | --- | --- |
| `GET /` | The built view from `--view`, with a self-only `Content-Security-Policy` including `frame-ancestors 'none'`, `X-Frame-Options: DENY` and `Cache-Control: no-cache`. With no bundle, one sentence naming `npm run build` | 200, 503 |
| `GET /assets/{file}` | A hashed file of the bundle, cached long. A path leaving the folder, an encoded separator or a symlink out is refused in a sentence, and a folder lists nothing | 200, 400, 404 |
| `GET /api/agents/{agent}` | The entry with `module` and `digest`, `refused` when it has one, `samples` from `--samples`, and `plan` as the bytes of the file | 200, 404 |
| `GET /api/runs` | The newest 100 runs, newest first, each with `id`, `agent`, `state`, `created`, `durationMs`, `spend`, `currency` and `pendingApprovals`, totalled from the run's events, and `actor`, who started it (`kind` of `api-key`, `system`, `none` or `dev`, and `name` when there is one), with `reason` when a skipped scheduled time started nothing. Only runs of agents the key may reach are listed | 200 |
| `GET /api/workers` | Each worker's `generation`, `address`, whether it is `current` and its `liveRuns`, for `baori dev` to retire one | 200 |
| `GET /api/agents` | Gives `mode` and `allowRemote` and lists the loaded plans, each with `module` and `digest`, the sha256 hex of the file's bytes; a plan that will not run carries `refused` with the reason, under the agent name it declares or else its file name | 200 |
| `POST /api/reload` | Reads the plans directory again, checks each file as at start-up, then lists. A file refused now replaces its earlier good version and blocks only that agent; runs already started are not affected, see [technical.md](technical.md) | 200, also when a plan is refused; an error, with no plan valid, when the guard's embedded schema does not compile; 422 for an open route on a guard started with `--allow-remote`, keeping the previous routes |
| `POST /api/reload` with `{worker, digests}` | A swap. The connection and the worker address must be loopback, and the plan files must match `digests`, or it refuses in a sentence and changes nothing. On acceptance plans and worker change together under one lock, and a run keeps the worker it started on (`Run.Worker`). A plan file the guard refuses, such as a second file for one agent, is named in the 409's sentence; a file name starting with a dot is not a plan | 200 `{generation}`, 400, 403, 409, 422 for an open route on a guard started with `--allow-remote` |
| `POST /api/runs` | `agent`, `input`, optional `threadId`; starts a run with a key that may run the agent. The guard decides the way in and records the key as the actor | 202 `{runId}`; 400 bad input; 401 or 403 for the key; 403 for an agent with no http or mcp route; 404 unknown agent; 422 refused plan, including a file that cannot be read as a plan (`the plan does not match the contract: it is not valid JSON: ...`) |
| `GET /api/runs/{id}` | Also gives `plan`, the plan the run started on. The run and its step results. A result carries `cutOff` when the step was ended only by its group's cancel, including a retry that cancel interrupted and a sub-agent cancelled at its output, or kept from starting by a sibling, and `binding` with `skipped` for what a skipped approval recorded | 200, 404 |
| `GET /api/runs/{id}/events` | The SSE stream, see [technical.md](technical.md). It also carries `model.text` frames live, with no `id` line, after the stored events of each read, and one catch-up `model.text` per streaming step on connect. The `shows` of `approval.requested` can carry `baori.failedSteps`, a list of `{path, error}`, when the approval was asked because a false was not trusted after a step in the run failed, and `baori.falseNotTrusted`, one sentence, when the guard could not rely on the false by the check in the plan. `expiresAt` on that event is in milliseconds | 200, 400 bad `from`, 404 |
| `GET /api/approvals` | `{approvals}`, the pending approvals. `expiresAt`, as an RFC 3339 string, is present when the approval has a `within`, and `falseNotTrusted`, one sentence, when the guard asked though the worker's condition answered false. Each carries `revision`, the revision of its current values, and `agreed` once an approved change has been kept; `agreed` laid over `proposed` gives the current values. `failedSteps`, a list of `{path, error}`, is present when a false was not trusted because a step in the run failed; it is outside `shows`, `proposed` and the digest, and absent otherwise | 200 |
| `POST /api/approvals/{id}` | `decision` (`approved` or `declined`), `by`, `revision` from `GET /api/approvals`, optional `slot`, `change`, `comment`, `via` | 200 the approval, with `reopened` when the answer voided earlier ones and `failedSteps` as in `GET /api/approvals`; 400 for a missing `revision`, a bad slot, a field that may not change, or a change outside its limit: a number above the proposed value or below zero, text in place of a number held as text that will not parse or is outside the same limits, or text with a digit in it over a null, absent, object or list value, see [technical.md](technical.md); 404; 409 already answered or a stale `revision`, with nothing recorded, or an answer at or after the deadline, approve or decline, with the sentence `approval <id>: the time to answer ran out at <RFC 3339 UTC>, and the run stopped`, which wins over a stale `revision` or a raised amount |
| `GET /api/parked` | The unknown writes of parked runs, including a run parked by a refused retry: run, step, tool, operation id, key, what is unknown | 200 |
| `POST /api/parked/{id}` | `{id}` is the run id; requires `operationId`, `happened`, `by` | 200 `{operationId, status}`; 400 when one is missing; 404; 409 for a write the run is not parked on, including a repeat |
| `POST /api/runs/{id}/budget` | `{id}` is a run parked at its budget; requires `by` and either `raise` (the new limit) or `stop: true` | 200 `{runId, stopped}`; 400 for neither or both, or a raise not above the spend so far or above `park.most`; 404; 409 when the run already moved on |
| `POST /api/events` | `name`, optional `source`, `runId`, `payload`; delivers an outside event | 200 `{delivered}`; 403 unless the connection is from loopback |
| `GET /api/outbox` | The local outbox | 200 |
