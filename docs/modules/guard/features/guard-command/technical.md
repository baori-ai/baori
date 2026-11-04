# The guard command: technical

**Source:** `runtime/cmd/guard`, over `runtime/internal/server` and `runtime/internal/engine`.

## Commands

| Arguments | Behaviour | Exit |
| --- | --- | --- |
| `version` | `baori guard 0.1.0` on stdout | 0 |
| `serve` and flags | Serves until interrupted or SIGTERM, then shuts down within 5 seconds | 0, or 1 on an error |
| anything else, or none | A sentence naming `guard serve` and `guard version` on stderr | 1 |

## `guard serve` flags

| Flag | Default | Meaning |
| --- | --- | --- |
| `--addr` | `127.0.0.1:4317` | Address to listen on |
| `--plans` | `.baori/plans` | Directory of compiled plans; a missing directory stops the start |
| `--worker` | `http://127.0.0.1:4318` | Address of the worker |
| `--mode` | `fakes` | `fakes` or `live` |
| `--allow-remote` | off | Allow a non-loopback `--addr`; without it, such an address is refused |

At start it asks the worker's `GET /health` with a 2 second limit; no answer logs a warning and serving goes on. The API has no authentication. `--allow-remote` also allows any `Host`, so it exposes everything except `POST /api/events`, which still answers loopback connections only; the origin and JSON checks stay on.

## HTTP API

The endpoints and request checks are in [api.md](api.md).

## Event stream

SSE frames carry `id: <seq>` and the event as JSON. It starts at `?from=`, otherwise after `Last-Event-ID`, otherwise from the beginning, and ends after `RUN_FINISHED` or `RUN_ERROR`, so a paused run keeps its stream open. A reader subscribes to the hub before reading the store and re-reads from its last seq on each wake-up. The hub's channels hold one signal and carry no data: `Notify` never blocks, and a reader already due a wake-up keeps the one it has, so a slow reader never holds a run back. Each batch has a 30 second write deadline.

## Run statuses

`running`, `waiting` (an approval or an outside event), `parked` (an unknown write), and the final `completed`, `stopped`, `failed`.

## Writes and approvals

- Operation ids are minted once per intent, or taken from the binding approval. The operation goes `pending` then `sent` before the request leaves. A done operation cannot be sent again; a failed one may be retried under the same id. A retry with another input under that id is refused: the step ends `refused` after a stated failure, and the run parks after an attempt with no usable answer.
- `POST /api/parked/{id}` names the write in `operationId`, so a repeated settlement cannot land on another write.
- No usable answer leaves the write `unknown`: no connection, a 5xx without a JSON `error`, or an answer below 400 that is not JSON, has the wrong shape or is a `null` body, a 3xx whatever its body says, or an answer at any other status with a key that differs only by case from a field the guard reads or with an `error` it cannot stand on: one with no message, one beside a field the guard reads, or one of the wrong shape. An `error` of `null` states no failure. A redirect is never followed, on any endpoint, so only the worker's address hears a request. It is retried under the same id only while the tool declares idempotency within its retention; otherwise the run parks, and no fallback runs. A retry the guard refuses also parks the run: `guard.blocked` or `approval.refused` says why, the operation goes back to `unknown`, nothing more is sent and `GET /api/parked` lists the write. `run.parked` carries the digest of the input last sent, not of the refused one.
- An approval's `binds` resolves to one write, at the request and again in the check before the write. Both searches match only a tool step with write access, so a step of that name that is no write is passed over. The exact path wins, at each level from the approval's group outwards, and an agent step ends the levels, since a sub-agent has a plan of its own. Only when no level has that path does it look deeper, leaving out what lies inside a sub-agent: one match at the nearest level that has any is taken, and two or more fail the approval, as does none. With two or more, every candidate counts as bound by the failed approval, so the check refuses each of them.
- An approval with a binding maps the write's input when it is requested. The final input is that proposal with the approved changes applied, and every attempt of the write must equal it, or it gets `approval.refused` and nothing is sent. Key presence counts as well as value, so a field added to the approved input or dropped from it is refused, null included. The step then ends `refused`, or the run parks when an earlier attempt had no usable answer.
- The check walks the plan, not the saved results: every approval binding the write must have finished with an answer or been skipped. One that failed or never ran refuses the write, whatever its `optional` or `otherwise` setting.
- A write that names an approval (`approval:`) must be bound by an approval of that id, directly or through a write it falls back from. Otherwise it gets `approval.refused`, sends nothing and fails the run. Whether that approval was answered or skipped is the check above.
- A write fallback is also held to the approvals of every write it falls back from, up the chain. Each one that failed or never ran refuses the fallback, and one that was skipped does not hold it. Its mapped input must equal the approved input on every field that input has: an approved field left out is refused unless it was approved as null, and a field of the fallback's own is not compared, null included. Key presence counts only on the write itself. A refused fallback gets `approval.refused`, sends nothing and fails the run, even when the write is optional. A fallback that is no write is not held.
- A change is held to the proposed value, not to the current one. If the proposed value is a number, the change must be a number between zero and it. If the proposed value is text with a digit in it, the change must be text, and both must parse as plain decimals (digits, a point and a sign, so no exponent, thousands separator or currency) with the change between zero and the proposed value. Otherwise a number, list or object is refused, and text, a boolean or null passes; there are two exceptions: text with a digit in it is refused when the proposed value is null or absent, and when it is an object or list. A refused change gets 400, records no answer and leaves the slot open.
- An approved change is kept in `Approval.agreed`, which outlives the answers a later change voids, and the write sends the proposal with `agreed` applied. An approved answer that changes a current value moves `Approval.revision` on from its start at 1, voids the earlier answers, lists their slots in `Approval.reopened` and tells the channels again; those people must approve the new values. That answer stands as the only one. An answer repeating the current value moves nothing.
- Answers are compare-and-set in the store. Every answer names the revision it saw, and a missing one gets 400. An approval already completed, a stale revision, a taken slot, or a person who has answered already gets 409, with nothing recorded. A completed approval resumes the run once.
- A refused step is saved as `refused` and emitted as `STEP_FINISHED` `failed`, and no fallback runs. A refusal after an attempt with no usable answer is not this case: the step is `parked`, whichever refusal above caused it.

The reasoning is in `docs/decisions-during-build.md`.

## Conditions and gates

- A `/condition` answer must be `{ result: boolean }`. Anything else, such as `{}`, a `null` body or `{"result":"false"}`, is no usable answer and is retried within the step's tries; it never reads as false or true. `result` is read by that exact key: a case variant, alone or beside `result`, makes the answer unusable. This case check covers `/map`, `/execute`, `/condition`, `/output`, `/fake` and `/reconcile`, and goes down only through the fields the guard reads, never into a value it only passes on.
- A condition that cannot be evaluated fails an approval rather than skipping it, at the request and when a change reruns the condition. If the plan carries on past that failure, the bound write is refused. A rerun condition that answers false still does not stop the write.
- Once any step in the run has failed, a false from an approval's condition is not trusted, whatever the condition reads (FR-52, D-01M6K15JPFEF379KNQ0NFN6XQV): the approval goes to its approvers instead of being skipped. The whole run so far counts, at any depth and in plan order, including from inside a sub-agent looking out and from outside looking in. A step counts when its saved status is `failed` or `refused`; `stopped`, `waiting`, `parked` and `running` do not, and neither does a skipped step or anything under it. Only a fallback that ended `done` clears its step: one that was skipped or failed leaves the step failed, and a fallback that failed counts as well. A group whose fallback answered does not count itself and its unrun children do not count, but a child that failed inside it still does. A step with no result counts, with the error `it did not run`, only under a group that failed, because elsewhere its turn has not come. `readsPartial` and the condition's reads decide nothing. The saved results rebuild this on a resume, inside a failed group too. A false that skips a group or sub-agent through its own `.when` still skips it, approvals inside included, after a failure too.
- Such a request adds `baori.failedSteps` to the `shows` of `approval.requested`, a list of `{path, error}`, and adds ` (a step in this run failed: <paths>)` to each outbox message. The approval itself carries the same list as `failedSteps`, in `GET /api/approvals` and the answer's response. Neither is in the approval's saved `shows`, its proposed values, its digest, its output or anything sent to the worker. The rest goes as any other approval, and a decline or a change works as usual. A true beside a failed step is asked as any other, without the key, the field or the text, and a false in a run with no failed step still skips. This covers the first evaluation only: a rerun after a change is as above, so its false does not stop the write. A false on a condition of any other step kind is read as before.
- An approval with `shows` that is asked for, and whose `/map` answer has no object, fails.
- A gate that cannot be evaluated fails the run: the gate is `failed`, the run ends `failed` and no `gate.stopped` is emitted, whatever its `otherwise`, `optional` or `orUse`. This holds wherever the gate sits: the failure passes up through an agent or parallel step, saved as `gateUnread` on each one, and the `optional`, `orContinue`, `otherwise` or `orUse` of that step does not carry the plan past it. In a parallel group it counts for a failing group even when another child failed first, including a gate cut off because that child failed. A child that answered a clear false first still stops the run, and a child's unknown write parks it first, with the run failing after the settlement. An agent, parallel or sequence step whose own condition cannot be evaluated sets the mark too when it holds a gate in its children or sub-agent plan, at any depth and in their fallbacks: nothing can then say the gate does not apply, so its own settings do not carry the plan past it and the run fails. A gate only in that step's own `orUse` does not count, and the fallback still runs. A false on the condition still skips the step, and a failure cleared by a retry still runs the gate. A condition on any other step does not set the mark and follows that step's own settings. Only a gate that answers false stops the run.

## Tests

`npm run test:go` runs `go test -race -cover ./...` from `runtime/`: 377 top-level test functions on 4 November 2026 (engine 214, server 51, store/memory 34, worker 24, cmd/guard 10, workertest 10, plan 9, schema 9, bind 8, events 6, wire 2). The engine tests use the stub worker directly and include the refund example; `transport_test.go` and the server tests go over HTTP. Streams are checked against `packages/contract/schema/events.json`. `test/guard-acceptance.test.ts` runs the Go tests proving each acceptance criterion, plus lint and the coverage floor; which tests prove which criterion is listed in `test/guard-acceptance-proofs.ts`, with its later rows in `test/guard-acceptance-proofs-later.ts`.
