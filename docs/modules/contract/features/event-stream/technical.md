# The event stream: technical

**Schema:** `packages/contract/schema/events.json`, id `https://baori.ai/schema/events.json`. **Validator:** `checkEvent` (one event at a time). **Type:** `Event`.

## Format

JSON Lines: one event per line. Required on every event: `type`, `timestamp` (epoch milliseconds), `runId`. Also: `seq` (1, 2, 3 in order within a run), `threadId`, `trace`, `rawEvent`.

`trace` is W3C trace context: `traceId` (32 hex), `spanId` (16 hex), optional `parentSpanId` (16 hex).

## Types

AG-UI, names and fields unchanged: `RUN_STARTED`, `RUN_FINISHED`, `RUN_ERROR`, `STEP_STARTED`, `STEP_FINISHED`, `TOOL_CALL_START`, `TOOL_CALL_ARGS`, `TOOL_CALL_END`, `TOOL_CALL_RESULT`, `TEXT_MESSAGE_START`, `TEXT_MESSAGE_CONTENT`, `TEXT_MESSAGE_END`, `STATE_SNAPSHOT`, `CUSTOM`.

A `CUSTOM` event requires `name` and `value` (an object). `name` is one of 21 values:

| Area | Names |
| --- | --- |
| Approvals | `approval.requested`, `approval.reminded`, `approval.escalated`, `approval.answered`, `approval.skipped`, `approval.bound`, `approval.refused` |
| Flow | `gate.stopped`, `wait.started`, `wait.ended`, `fallback.used`, `agent.started`, `agent.finished`, `run.parked` |
| Writes | `write.sent`, `write.reconciled` |
| Money | `cost.updated`, `budget.stopped` |
| Data and guard | `data.flow`, `guard.blocked` |
| Channels | `notify.sent` |

The schema's `allOf` checks the `value` shape per name.

## Known gap

`customEventNames` in `src/index.ts` exports only the first twelve names. Read the enum in the schema, or `schemas.events`, until it is fixed.
