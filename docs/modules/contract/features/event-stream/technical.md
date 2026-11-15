# The event stream: technical

**Schema:** `packages/contract/schema/events.json`, id `https://baori.ai/schema/events.json`. **Validator:** `checkEvent` (one event at a time). **Type:** `Event`.

## Format

JSON Lines: one event per line. Required on every event: `type`, `timestamp` (epoch milliseconds), `runId`. Also: `seq` (1, 2, 3 in order within a run), `threadId`, `trace`, `rawEvent`.

`trace` is W3C trace context: `traceId` (32 hex), `spanId` (16 hex), optional `parentSpanId` (16 hex).

`RUN_STARTED` carries the run `input` only when the agent sets `data.captureContent: true`, compiled into the plan as `captureContent`. With it off, the default, the run input is not kept in the event; the run itself still holds it. This closes the gap where the schema said the input was omitted with captureContent off while the guard still wrote it. The same rule decides what content leaves in trace spans ([Traces](../../../../instructions/telemetry/README.md)).

## Types

AG-UI, names and fields unchanged: `RUN_STARTED`, `RUN_FINISHED`, `RUN_ERROR`, `STEP_STARTED`, `STEP_FINISHED`, `TOOL_CALL_START`, `TOOL_CALL_ARGS`, `TOOL_CALL_END`, `TOOL_CALL_RESULT`, `TEXT_MESSAGE_START`, `TEXT_MESSAGE_CONTENT`, `TEXT_MESSAGE_END`, `STATE_SNAPSHOT`, `CUSTOM`.

A `CUSTOM` event requires `name` and `value` (an object). `name` is one of 26 values:

| Area           | Names                                                                                                                                                                                                                                                                                                                                                                                                                     |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Approvals      | `approval.requested`, `approval.reminded`, `approval.escalated`, `approval.answered`, `approval.skipped`, `approval.bound`, `approval.refused`, `approval.expired`, `approval.answer_refused` (an answer from a channel refused before it was recorded, with the reason and the channel's user id, never a token; `notify.sent` of an approval card carries `approvalId`, `card`, `thread` and, when it failed, `reason`) |
| Live only      | `model.text`, never in the event log                                                                                                                                                                                                                                                                                                                                                                                      |
| Flow           | `gate.stopped`, `wait.started`, `wait.ended`, `fallback.used`, `agent.started`, `agent.finished`, `run.parked`                                                                                                                                                                                                                                                                                                            |
| Writes         | `write.sent`, `write.reconciled`                                                                                                                                                                                                                                                                                                                                                                                          |
| Money          | `cost.updated`, `budget.stopped`, `budget.raised`                                                                                                                                                                                                                                                                                                                                                                         |
| Models         | `model.attempt`                                                                                                                                                                                                                                                                                                                                                                                                           |
| Connectors     | `connector.called`, one per connector tool the guard ran, refused or tried without a usable answer                                                                                                                                                                                                                                                                                                                        |
| Data and guard | `data.flow`, `guard.blocked`                                                                                                                                                                                                                                                                                                                                                                                              |
| Channels       | `notify.sent`                                                                                                                                                                                                                                                                                                                                                                                                             |

`write.sent` means dispatched, not delivered: the guard records it before the request leaves. On a write the sealed process denied, the stream holds that one `write.sent`, nothing left the process, and no further `write.sent` follows.

The schema's `allOf` checks the `value` shape per name.

The schema is closed: root `unevaluatedProperties: false`, so a field outside it is refused, on the AG-UI events too. The free-form maps are named and marked `additionalProperties: true`: `STATE_SNAPSHOT`'s `snapshot`, `CUSTOM`'s `value`, and `shows`, `proposed` and `change` in the approval values.

`STEP_STARTED` may carry `readsPartial`, true when the recorded reads may be incomplete. `CUSTOM` may carry `by`, the person who settled an unknown write, on `write.reconciled`. The guard emits that event, and no example stream shows it.

`approval.expired` says the time to answer ran out, so the run stopped with nothing sent. Exactly one is written per approval, before its `STEP_FINISHED`. `answeredBy` and `waitingFor` say who answered and who did not on a four-eyes approval. `expiresAt` on it and on `approval.requested` is epoch milliseconds; on the approval in `GET /api/approvals` it is an RFC 3339 string.

`baori.` is a reserved key prefix in the `shows` of `approval.requested`: `baori.failedSteps` is a list of `{path, error}`, and `baori.falseNotTrusted` is one sentence saying why the guard did not rely on the worker's false. A bound package write whose input schema names a value with a `oneOf` of a `const` and a `title` adds that title under `baori.` and the field's dotted path, so a Zendesk comment shows `baori.ticket.comment.public` as `internal note` or `public reply to the customer`. Neither is in the digest, `Proposed` or what the worker sees.

## Generated names

`customEventNames` and the `CustomEventName` type are generated from the schema enum, so they list all 22 names.
