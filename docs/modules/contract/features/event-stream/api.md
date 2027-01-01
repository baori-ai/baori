# Event stream: API

The public event-stream surface of `@baori/contract`. Every name here is exported from `src/index.ts`. The source of truth for all of them is `schema/events.json`.

## Exports

| Export             | Kind     | Shape                                           | Source in `schema/events.json` |
| ------------------ | -------- | ----------------------------------------------- | ------------------------------ |
| `eventTypes`       | value    | the 14 AG-UI event types, as a readonly list    | the `type` enum                |
| `customEventNames` | value    | the 49 Baori `CUSTOM` names, as a readonly list | the `CUSTOM` `name` enum       |
| `CustomEventName`  | type     | the union of the 49 names in `customEventNames` | the `CUSTOM` `name` enum       |
| `checkEvent`       | function | `(value: unknown) => Checked<Event>`            | the whole schema               |

## How they relate to the schema

- `customEventNames` and `CustomEventName` are generated into `src/types.ts` by `npm run generate --workspace packages/contract`. Do not edit them by hand; change the schema and regenerate.
- A test proves each exported list equals its schema enum (rule RL-ac08).
- `checkEvent` validates one event against `events.json` with the same Ajv instance as `checkPlan` and `checkManifest`. It returns `{ ok: true, value }` or `{ ok: false, problems }`, where each problem is `{ path, message }` and `path` is the JSON pointer of the failing value.
- The schema's `allOf` checks the `value` shape for each `CUSTOM` name, so a known name with the wrong value fails `checkEvent`.
- The schema is closed, so a field outside it fails `checkEvent`. Only the named free-form maps take free fields: `snapshot`, `value`, `shows`, `proposed` and `change`.
- `model.text` carries `step`, `attemptId` (the step path and attempt number, as `type/1`), `sequence` (from 1 within its attempt) and `text`, and nothing else. It is sent live over the event stream with no `seq` and no SSE id, and never stored; a reader joining mid-stream gets one with the text so far under the latest sequence number.
- `parkReasons` and `ParkReason` are generated from the `reason` enum of `run.parked` in the same way.
- `run.parked` carries `step`, `reason` and `sentence`. `reason` is one closed code: `budget`, `unknown-write` or `version-unavailable`; the sentence is for a person. A budget park names `envelope`, `field` and `budget`, and an unknown write its `operationId`. It may carry `digest`, `runTotal`, `most` and `estimate`: a known cost, with `itemsFinished` and `itemsLeft` when it rests on a loop's items, or the word `unknown` with `estimateUnknown` saying why.
- `budget.finish_allowed` carries `step`, `by`, `envelope` and `field`: a person let the parked step finish, and the run ends after it.
- `budget.stopped` may carry `step`, `reason`, `by` (who stopped a parked run, or the budget when the park wait passed), `runTotal` and `budget`, and nothing else.
- `RUN_FINISHED` with the outcome `stopped` carries `stoppedBy`, the step that stopped the run, and `reason` when the flow gives one with `.orStop(reason)` on that line. A declined approval has no `reason`, since that sentence is about nobody answering.
- `connector.called` carries `step`, `connection`, `tool` (the grant name, `<connection>/<tool>`), `access` (`read` or `write`) and `outcome` (`executed`, `refused` or `failed`). It may carry `hash` (the tool's hash as the build compiled it, left out when the build compiled no such tool), `source` (`recorded`, `example`, `fake` or `live`: where the answer came from) and `reason` (why the guard refused), and nothing else. It never carries an input or an answer. `failed` means the call was tried and gave no usable answer, so a failed write may have reached the far side. A failed call names `live` as its source when the guard called it live, and no source on fakes. See [connectors](../../../../instructions/connectors/README.md).
- `model.attempt` carries `step`, `model`, `modelId`, `connection`, `attempt`, `outcome`, `cost`, and may carry `estimate`, `requestId` and `reason`; see [models](../../../../instructions/models/README.md).
- `approval.expired` carries `approvalId`, `step`, `expiresAt`, `reason`, `answeredBy` and `waitingFor`. `approval.requested` may carry `expiresAt`. Both are epoch milliseconds, where `GET /api/approvals` gives the same deadline as RFC 3339.
- `shows` on `approval.requested` may hold a plain label of a bound package write's value, such as `baori.ticket.comment.public` with `internal note` or `public reply to the customer`. It is not in the digest or the approval's saved `shows`.
- `shows` on `approval.requested` may hold the reserved key `baori.falseNotTrusted`, a sentence saying why the guard asked though the worker answered false. It is not in the digest or the approval's saved `shows`.

## Example

This event is the first `approval.requested` line of `examples/refund/events.jsonl`, so it passes `checkEvent`. `customEventNames` has 23 entries.

```ts
import { checkEvent, customEventNames, type CustomEventName } from '@baori/contract'

const name: CustomEventName = 'approval.requested'
const event = {
  type: 'CUSTOM',
  timestamp: 1793714400237,
  runId: 'run_01JX3K0',
  seq: 33,
  trace: { traceId: '4bf92f3577b34da6a3ce929d0e0e4736', spanId: 'a1b2c3d4e5f6000a' },
  name: 'approval.requested',
  value: {
    approvalId: 'apr_01JX3K1',
    step: {
      id: 'largeRefund',
      path: 'largeRefund',
      kind: 'approval',
      title: 'When order total is over 100, support lead approves within 2 days',
    },
    approvers: ['support-lead'],
    count: 1,
    via: { email: true, console: true },
    shows: { orderId: '1042', amount: 140, customer: 'Nadia Verhoeven' },
    canChange: ['amount'],
    within: 172800000,
    expiresAt: 1793887200236,
    binds: { id: 'refund', path: 'refund', kind: 'tool' },
    operationId: 'op_01JX3K2',
    digest: 'sha256:3f1c9a7e',
    policyVersion: 'refund@1.0.0',
    proposed: { orderId: '1042', amount: 140 },
  },
}
const result = checkEvent(event)
if (!result.ok) console.error(result.problems)
console.log(customEventNames.includes(name))
```

See [technical.md](technical.md) for the full list of names and the event shapes.
