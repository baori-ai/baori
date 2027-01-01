# Low-level design: the first slice (v3)

Prepared: 2 November 2026. Status: the document coding starts from (decision 44), revised with the two validation rounds (decision 45). Replaces v2. Changes from v2 are marked **(v3)**. Decisions 38 to 45 are in `docs/design/decisions-38-45.md`; the second validation round in `docs/design/validation-round-2.md`.

The lens for every section, in Haider's words: the framework carries the complexity and the visual debt; the person creating an agent enjoys it; the result is fluent and explainable, so they can show it to a non-coder who understands it; AI can predict it, and a human can understand it.

The first milestone: `npm run dev`, press play, watch the refund ticket travel, approve with a changed amount, within 60 seconds, with no model key.

## 0. The spine

```
agents/refund/agent.ts (the flow)  +  steps/*.ts (the classes)  +  agent.yaml (what it may do)
          |  baori build: code, zero tokens
          v
   .baori/plans/refund.json        the plan: what the runtime runs, what the view draws
          |
          |   baori dev starts three things
          v
  +-------------------+   local HTTP (Connect RPC later)   +---------------------------+
  | Go runtime        | <-------------------------------> | TypeScript worker         |
  | the guard: order, |   /map /execute /condition        | the agent's own code:     |
  | parallel, gates,  |   /output /fake                   | mappings, conditions,     |
  | approvals, waits, |                                   | tool bodies, fakes,       |
  | writes, budgets,  |                                   | notifications             |
  | events            |                                   |                           |
  +-------------------+                                   +---------------------------+
          |  SSE event stream (AG-UI format)
          v
  +-------------------+
  | living view       |  draws the plan, plays the stream, answers approvals
  +-------------------+
```

Three rules keep it honest and cheap:

1. AI writes the agent; code draws the screen. The view draws only the plan and moves only on events. It can never show what the agent will not do, and **(v3)** where it cannot know, it says so ("reads may be incomplete").
2. Go never evaluates user code. Mappings, conditions and tool bodies run in the worker; Go orchestrates, enforces and records. AI model calls are Go's, faked through `/fake` in fakes mode, so fakes and live follow the same path.
3. Every redraw and every play on fakes is zero tokens.

## 1. What the person writes

### 1.1 The flow

```ts
export default class Refund extends Agent {
  input = Ticket
  output = RefundResult

  flow() {
    return this.step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .orHandOver('support')
      .parallel('lookups', [step(LookupOrder), step(LookupCustomer).optional()])
      .step(FraudCheck)
      .stopUnless((c) => c.fraud.ok)
      .orHandOver('fraud-team')
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .withinDays(2)
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .withinDays(2)
      .waitMinutes(10)
      .step(IssueRefund)
      .tries(2)
      .orUse(ManualRefund)
      .step(DraftRefundReply)
      .orUse(TemplateReply)
      .notify(RefundIssued)
      .onFailed()
      .alert('#support-ai')
  }
}
```

Read aloud to a non-coder: "Classify the ticket. Stop unless it is a refund, otherwise hand it to support. Look up the order and, if you can, the customer. Check for fraud; stop unless it looks clean. Over 100 euros the large-refund approval, within two days; over a thousand, four eyes. Wait ten minutes. Issue the refund, two tries, or fall back to a manual refund. Draft the reply, or use the template. Tell the team. If anything fails, alert the support channel." The living view shows this paragraph as a picture, line for line.

**(v3)** Nothing in this flow or its classes changed in the validation rounds. Everything added below is carried by the runtime and the connectors, invisibly.

**As built** (3 November 2026). The flow in `examples/acme-shop/agents/refund/agent.ts` is the one above plus the lines the hand-written plan needs, each logged in `docs/decisions-during-build.md`: `.with` where wiring by name cannot pick the source, `.output` for the agent's result, `.as` for the two ids no class gives, and `.title` for the sentences no class gives. Prettier lays it out one call per line; shown here with the lines grouped:

```ts
const lookups = [
  step(LookupOrder).with((c: Begin) => ({ id: c.input.orderId })),
  step(LookupCustomer)
    .optional()
    .with((c: Begin) => ({ id: c.input.customerId })),
] as const

export default class Refund extends Agent {
  override readonly input = Ticket
  override readonly output = RefundResult

  override flow(): AgentFlow {
    return this.step(ClassifyTicket)
      .stopUnless((c) => c.type === 'refund')
      .orHandOver('support')
      .title('Stop unless the type is refund')
      .parallel('lookups', lookups)
      .title('Look up the order and the customer')
      .step(FraudCheck)
      .with((c) => ({ customerId: c.customer?.id, amount: c.order.total }))
      .stopUnless((c) => c.fraud.ok)
      .orHandOver('fraud-team')
      .title('Stop unless it looks clean')
      .approval(LargeRefund)
      .when((c) => c.order.total > 100)
      .withinDays(2)
      .title('Over 100 EUR: the support lead approves, within 2 days')
      .approval(FourEyes)
      .when((c) => c.order.total > 1000)
      .withinDays(2)
      .title('Over 1000 EUR: two people approve, within 2 days')
      .waitMinutes(10)
      .as('coolOff')
      .step(IssueRefund)
      .tries(2)
      .orUse(ManualRefund)
      .with((c) => ({ orderId: c.order.id, amount: c.largeRefund.amount }))
      .title('Issue the refund, two tries, or fall back to a manual refund')
      .step(DraftRefundReply)
      .orUse(TemplateReply)
      .with((c) => ({ name: c.customer?.name, orderId: c.order.id, amount: c.refund.amount }))
      .title('Draft the reply, or use the template')
      .notify(RefundIssued)
      .as('tellTeam')
      .output((c) => ({ refunded: c.refund.ok, amount: c.refund.amount, reply: c.reply }))
      .onFailed()
      .alert('#support-ai')
  }
}
```

Compiling it gives the bytes of `packages/contract/examples/refund/plan.json` (`examples/acme-shop/test/refund-plan.test.ts`).

### 1.2 The classes

| Base class     | Owns                                                                                                                                                                                                                      | Example                      |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- |
| `Tool`         | `input`, `output`, `access` (write only when it writes), `run`, optional `failed`, optional `reconcile(op)` **(v3)**, `key`, `service`, `secrets`, `tries`, `backoff`, `timeout`, `untrusted`, optional `unique` **(v3)** | `LookupOrder`, `IssueRefund` |
| `AiStep`       | `input`, `output`, `model`, `prompt`, `skill`, `budget`                                                                                                                                                                   | `ClassifyTicket`             |
| `CodeStep`     | `output`, `run`                                                                                                                                                                                                           | `CheckPolicy`                |
| `Approval`     | `approvers`, `count`, `via`, `canChange`, `show(c)`, reminders, escalation                                                                                                                                                | `LargeRefund`, `FourEyes`    |
| `Notification` | `via`, `only`, one `to<Channel>(c)` method per channel                                                                                                                                                                    | `RefundIssued`               |
| `Event`        | `source`, `payload`                                                                                                                                                                                                       | `CustomerReplied`            |
| `Agent`        | `input`, `output`, `flow()`, `unique`, `queue`                                                                                                                                                                            | `Refund`, `FraudCheck`       |

Three-line classes are the norm; every other property has an environment default that never widens a permission (decision 41).

```ts
export class LookupCustomer extends Tool {
  key = 'customer'
  input = z.object({ id: z.string() })
  output = Customer
  run({ id }: In<this>) {
    return shop.customers.find(id)
  }
}
```

**(v3)** Two optional things a write tool may add, both business rules, never required: `unique = ['orderId']` ("at most one of this write per order, ever", enforced by the store) and `reconcile(op)` ("ask the provider what happened to an operation whose outcome is unknown"). Retry safety needs neither; the runtime handles it (section 4.3).

### 1.3 The manifest (`agent.yaml`)

```yaml
# yaml-language-server: $schema=https://baori.ai/schema/agent.json
name: refund
version: 1.0.0
job: Decide whether a ticket is a refund request, check it, and issue the refund with a reply.
risk: medium # operational risk: low | medium | high; not an AI Act category
owner: { team: support, alerts: { slack: '#support-ai' } }
entry: [http, mcp, webhook:zendesk]
tools:
  lookup-order: read
  lookup-customer: read
  issue-refund:
    access: write
    secrets: [PAYMENTS_KEY]
    approval: largeRefund # the approval binds this write's full input
    unique: [orderId] # at most one refund per order, ever
    idempotency: { supported: true, retention: 24h, scope: account } # declared by the connector
    reconcile: true
steps:
  classify-ticket: cheap
  draft-refund-reply: { model: strong, skill: writing-refund-replies@1.0.0 }
agents: [fraud-check]
approvals:
  largeRefund: { approvers: [support-lead], email: true, canChange: [amount] }
  fourEyes: { approvers: [support-lead, finance], count: 2, email: true }
notifications:
  refund-issued: { slack: '#support' }
secrets:
  PAYMENTS_KEY: { hosts: [api.payments.example] }
budget:
  run: { money: { amount: 0.05, currency: EUR }, steps: 20, time: 2d }
  month: { money: { amount: 200, currency: EUR } }
```

**(v3)** `risk` is operational risk and the docs say so; it never maps to an AI Act category. The `idempotency` block is written by the connector package, not by the developer; it appears here because the manifest is the permission slip and the runtime reads it.

### 1.4 The project

```
agents/<name>/agent.ts, agent.yaml, samples.json (optional; generated from the input schema by default)
steps/, tools/, approvals/, notifications/, events/, fakes/, prompts/, skills/
baori.config.ts        project defaults, optional
```

## 2. The contract

Three JSON Schemas (2020-12, ids under `https://baori.ai/schema/`), TypeScript types generated from them, Go structs mirroring them. `packages/contract` is the source (v2.1, tests passing).

### 2.1 The plan

Root: `plan: 1`, `agent`, `namespace`, `version`, `title`, `input`, `output`, `outputReads`, `budget`, `risk`, `steps`, `onFailed`, `metadata`.

Common step fields: `id`, `kind`, `title` (the sentence the view shows), `reads`, `readsPartial` **(v3)**, `condition: { reads, label }`, `optional`, `after`, `orUse` (the fallback, inline), `otherwise`, `budget`, `retry`, `timeout`, `risk`, `untrusted`, `tags`, `metadata`.

| kind                           | Own fields                                                                                                                                                          | Output under the key                         |
| ------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------- |
| `tool`                         | `tool`, `service`, `access`, `hosts`, `secrets`, `input`, `output`, `connect`, `unique` **(v3)**, `idempotency` **(v3)**, `reconcile` **(v3)**, `approval` **(v3)** | the tool's output                            |
| `ai`                           | `step`, `model`, `prompt`, `skill`, `input`, `output`, `unwrap`                                                                                                     | the output, unwrapped when one field         |
| `code`                         | `output`, `unwrap`                                                                                                                                                  | what the function returned                   |
| `gate`                         | `condition`, `otherwise`                                                                                                                                            | `{ passed: true }`                           |
| `approval`                     | `approvers`, `count`, `via`, `shows`, `canChange`, `binds` **(v3)**, reminders, `within`, `otherwise`                                                               | `{ approved, by, comment, ...shown values }` |
| `notify`                       | `notification`, `via`, `text`, `dataClasses`                                                                                                                        | `{ sent }`                                   |
| `wait`                         | `for` or `until`                                                                                                                                                    | `{ waited }`                                 |
| `waitFor`                      | `event`, `source`, `within`, `otherwise`                                                                                                                            | the payload, or `{ received: false }`        |
| `agent`                        | `agent`, `plan` (inline)                                                                                                                                            | the sub-agent's output                       |
| `parallel`, `sequence`, `each` | `steps`, `concurrency`                                                                                                                                              | none                                         |

### 2.2 The manifest

As in 1.3. Tool entries may carry `unique`, `idempotency` and `reconcile` **(v3)**.

### 2.3 The event stream

AG-UI names unchanged; every event has `runId`, `seq`, `trace`, a `step` reference with `title` and `attempt`. **(v3)** `STEP_FINISHED.status` is one of `done`, `failed`, `skipped`, `stopped`, `waiting`, `unknown`, `parked`. Custom events: `approval.requested` (now with `binds`, `operationId`, `digest`, `policyVersion`, `proposed`), `approval.answered`, `approval.bound`, `approval.refused`, `gate.stopped`, `wait.started`, `wait.ended`, `fallback.used`, `write.sent`, `write.reconciled` **(v3)**, `run.parked` **(v3)**, `cost.updated`, `budget.stopped`, `data.flow`, `guard.blocked`, `notify.sent`, `agent.started`, `agent.finished`. **(v3)** Each event carries a durable id for deduplication; terminal states per step are explicit; the store is the ledger, OpenTelemetry an exporter.

## 3. The SDK (`baori`)

### 3.1 Import surface

```ts
import { Agent, Tool, AiStep, CodeStep, Approval, Notification, Event, step, HandOver } from 'baori'
import { AI, Tool as FakeTool } from 'baori/testing'
```

Drivers are never imported.

### 3.2 The flow builder

Every method returns the builder; a modifier applies to the step on the line before it. Methods: `.step`, `.parallel`, `.stopUnless`, `.approval`, `.notify`, `.wait<Unit>`, `.waitUntil`, `.waitFor`, `.output`, `.onFailed`. Modifiers: `.as`, `.with`, `.when` (optional label first), `.optional`, `.tries`, `.timeout...`, `.after<Unit>`, `.within<Unit>`, `.orUse`, `.orContinue`, `.orStop`, `.orHandOver`, `.orRetryLater`, `.budget`, `.untrusted`, `.trusted()` **(v3, audited declassification)**. The context type grows with each line; optional steps become `T | undefined`; one-field outputs are unwrapped.

**As built** (3 November 2026, `docs/decisions-during-build.md`): `.title('...')` on the line gives the sentences no class gives (gates, approvals, parallel groups, lines with tries or a fallback); every class also has a `title` property, the sentence-cased class name by default. A class declares its key as a readonly literal (`override readonly key = 'order'`), which is what the context type grows from. `Agent` has `key` and `title` too, for its use as a sub-agent step. A code step reads what its `.with` mapping reads. `.as` names ids no class gives; a wait without `.as` is `wait`. `waitFor`, `.timeout...`, `.orRetryLater`, `.budget`, `.untrusted` and `.trusted()` come after this change.

### 3.3 The compiler (`baori build`), all code

1. Discover `agents/*/agent.ts` and `agent.yaml`; validate every manifest; discover installed drivers from `package.json` metadata only, never by executing a package **(v3)**; write `.baori/drivers.d.ts` and the pinned activation list.
2. Instantiate the agent, call `flow()`, walk the nodes; merge the class's properties with the environment defaults, the narrower choice winning on permissions.
3. Wire inputs by name from provably unique sources; a collision or an unsafe guess is a build error with the sentence that says so (`.with` is the explicit mapping). Same for the output.
4. **(v3)** Record `reads` by running each mapping, condition, `show` and message against the recording proxy **in a separate process under Node's permission model** (no filesystem outside the project, no child processes, a time limit). A mapping that throws is a build error ("mappings must be pure"); a lint flags `Date.now()`, `Math.random()` and imports with side effects. Where the proxy knows the reads may be incomplete (a short-circuit, an untracked call), the step gets `readsPartial: true`. Build-time reads are for drawing only and never grant or deny anything.
5. Convert schemas once (Standard JSON Schema); reject constructs that cannot be represented rather than widening; `dataClass` passes through.
6. Approvals and notifications: `via` from the class, then `agent.yaml`, then the project's defaults; `shows` from `show(c)` reads; **(v3)** an approval named by a tool's `approval:` gets `binds` set to that tool's step.
7. Sub-agents compile inline with their own manifest; their permissions must be a subset of the parent's.
8. Declaration check: used but undeclared fails with a sentence; a write tool without `access = 'write'` fails; a child envelope above its parent fails; declared but unused warns. **(v3)** The compiler keeps the previous plan and prints a note when an AI step's output grows past one field ("c.type is now an object; update its readers").
9. Validate against `plan.json`; write `.baori/plans/<name>.json` and the samples; one line per agent.

**As built** (3 November 2026, `compileAgent` in `packages/baori`, settled in `docs/decisions-during-build.md`): each approval binds the next write after it in the flow, and a write whose `approval:` names an approval that does not come before it is a build error, as is an approval with no write after it. `baori.config.ts` lists each connection's tools and hosts; a tool takes its service and hosts from its connection, agent.yaml may only narrow them, and a connection's hosts must match the hosts of the secrets its tools use. The separate-process evaluation of step 4 is in place: a child `node --permission` process that may read the project and its installed packages only, with a time limit, the clock, random numbers and the environment sealed. The first error stops the compile and no plan is returned. Writing `.baori/plans` and the declared-but-unused warnings came with the CLI (change 01M6PK1RMJMKXPXG5DJE1J9EYT). Driver discovery, `readsPartial` and the output-growth note are not built: TD-01M6PS24814ETGHPAQYT41T2W4.

**As built** (4 November 2026, `docs/decisions-during-build.md`): the compiler does not hold step 6 and the note above in two shapes. A fallback naming an approval is not a placed line, so it is not checked, and a write naming an approval an earlier write took compiles with that approval bound to the earlier write. The guard refuses both at run time with `approval.refused`. The compiler side is left for separate work (TD-01M6JSZB33GJTMNZXPFJC969A3).

**As built** (4 November 2026, `docs/decisions-during-build.md`): a step may not read a sibling's output inside one parallel group. In `checkReads`, before the later-key refusal, the compiler stops with `sibling-read` on a mapping, condition, `shows`, `unique` or fallback that reads a key anywhere in another child's subtree, or another child's group id; `later-key` stays for a read outside any shared group. The sentence is built from plan ids, "LargeRefund reads order inside the lookups group; move it after the group", and the guard gives the same one for a hand-written plan. The rule reads declared reads only, so a read the plan does not declare is not caught.

### 3.4 Fakes (`baori/testing`)

`AI.fake`, `Tool.fake`, `Agent.fake`, keyed by class. In fakes mode every AI step needs a fake; tools run their own code against the project's in-process fake systems unless faked. **(v3)** Fakes mode in the slice: no keys loaded, no connectors activated, in-process fake systems only, an ephemeral scratch directory as the only writable path, no child processes (Node's permission model), and the guard refuses every outbound request it is asked to make. The promise the view shows: "no keys, no connectors; this run can only reach the fakes shipped with the example." Network sealing of the worker process itself comes with the sandbox (step 8), when the promise becomes "no external effects". A test fails if any fakes-mode path reaches live I/O, at each stage with that stage's boundary. Re-execution against real systems is a separate explicit mode with a new run id.

**As built** (5 November 2026, change 01M6NMPKCAZH3ZXR5FAAFA6Z0N): fakes mode seals the network further than this section says. The network is sealed ahead of step 8 by the two-process design: a front in the caller's process holds the socket and no project code, and project code runs in a child under Node's permission model with no network, no child process, no worker thread, no addons, no write outside one scratch folder, and only `TMPDIR` in its environment. The promise stays at what is proved and does not become step 8's "no external effects": Node describes its permission model as a seat belt for trusted code, not a guarantee against malicious code. The words the view shows do not change.

Limits of "a test fails if any fakes-mode path reaches live I/O":

- It holds as written for a denial nobody catches on a required step: the run fails after one attempt, whatever its tries, and the failure names `ERR_ACCESS_DENIED`. On an optional step, a step with `orUse`, or in a tool that catches its own denial, nothing leaves the process but the run carries on. A test pins each of the three.
- A denied write answers a stated failure, on fakes only. A denial proves only that the denied call sent nothing. In live mode the guard reads every stated failure the worker answers for a write as no usable answer: the operation is unknown and the run parks with no fallback (D-01M6ZG8MD50Q3PWAVC1TGY0092, `TestAC1InLiveModeADeniedWriteParksWithNoFallback`, `TestAC2OnFakesADeniedWriteOpensItsFallback`).
- Read access is the project root's entries minus dot entries, the framework and the installed packages, so `.env` is unread. Node follows symbolic links, so a link planted from outside the sealed child is followed, for a read and for a write in scratch. A tool inside the child cannot make one: `symlink` is denied by Node, and `cp`, which Node would let make one, is refused in the child.
- The child's flags (`sealedFlags` in `packages/baori/src/worker/child-flags.ts`) are `--permission`, `--no-experimental-sqlite`, `--allow-fs-read` for the read access above and for scratch, `--allow-fs-write` for scratch, and `--import` of the resolve hook, plus coverage flags on a coverage run. `--no-experimental-sqlite` is there because `node:sqlite` writes past the permission model (D-01M6P4G9CZ1G50KNDT2VQ55T9P), so no tool has a database on fakes, in scratch or elsewhere.
- AC-10 and INV-4 of this change (no write outside scratch) are held by those flags in the sealed child, within the limits above: a link planted from outside is still followed. The compile child builds its own flags and also runs with `--no-experimental-sqlite` (D-01M6P9QGPFXB4J25YY5D9DZNNM). They do not reach the calling process: `compileAgent` loads the agent file there first, unsealed, so its top-level code can still write outside the project (TD-01M6P8HK8NS9AJ1KWYABX375E9).
- A dead child is not restarted, since its in-process fake state would be lost.

### 3.5 The worker

Local HTTP in the slice, Connect RPC later, same messages: `POST /map` `{ agent, path, context }` returns `{ input, reads, readsPartial }`; `POST /execute` `{ agent, path, input, context, attempt, operationId }` returns `{ output, untrusted?, preview? }` or `{ error: { message, retryable } }`; `POST /reconcile` **(v3)** `{ agent, path, operationId }` returns `{ outcome, output? }`; `POST /condition`; `POST /output`; `POST /fake`; `GET /health`. Keys never reach the worker; **(v3)** the worker may hold the guard's public CA certificate, never private keys or provider credentials.

**As built** (4 November 2026): `POST /condition` requires `{ result: boolean }`. Any other answer is no usable answer, never a false or a true. Keys are exact on every message above except `GET /health`: at any status, a key differing only by case from a field the guard reads makes the answer no usable answer. A redirect is never followed, on any endpoint including `GET /health`, and a 3xx on a `POST` is no usable answer whatever its body says. An `{ error }` with no message, beside a field the guard reads, or of the wrong shape is no usable answer at any status, never a stated failure (FR-50); an `error` of `null` states no failure.

**As built** (5 November 2026, change 01M6NMPKCAZH3ZXR5FAAFA6Z0N): the real worker is `startWorker` from `baori/worker`, on `127.0.0.1:4318` by default, and it takes one compiled plan or several (`plans`, added by change 01M6PK1RMJMKXPXG5DJE1J9EYT, one front and one sealed child): a request naming an agent it was not started on gets a stated failure. Any process on the machine can call the worker's unauthenticated port, so live mode must not ship on it. Before a call reaches the child the front may answer 4xx; after that it answers only 200 with exactly the route's fields, 200 with a whole `{ error }`, or 500 with an empty body, never a 3xx. A read tool's throw is a stated failure with `retryable` true. On a write, a throw that is not a denial, or invalid output, answers 500 with an empty body, so the guard treats the effect as unknown and parks the run. `POST /output` runs the flow's `.output` mapping for the agent at `path`, empty for the top agent. `POST /reconcile` is carried and the guard does not read it in this slice. `untrusted` is never set on an `/execute` answer, since the guard marks a step untrusted from the plan.

## 4. The Go runtime (the guard, first slice)

Standard library only. Packages: `plan`, `engine`, `store`, `worker`, `events`, `server`.

### 4.1 The store interface (the DBOS seam)

```go
type Store interface {
  CreateRun(Run) error
  UpdateRun(Run) error                                  // every run status change goes through the store
  Runs(status string) ([]Run, error)                    // the parked list; an empty status lists them all
  SaveStep(runID, path string, r StepResult) error
  LoadRun(runID string) (Run, []StepResult, error)
  AppendEvent(runID string, e Event) (seq int, err error)
  Events(runID string, from int) ([]Event, error)
  CreateOperation(Operation) error                      // (v3) write-ahead intent
  UpdateOperation(id string, outcome Outcome) error     // (v3)
  Unresolved(runID string) ([]Operation, error)         // (v3) sent, not recorded
  ClaimUnique(tool string, key []string, opID string) (bool, error)   // (v3) the unique rule
  CreateApproval(Approval) error
  AnswerApproval(id string, a Answer) (Approval, error) // atomic compare-and-set per slot
  PendingApprovals() ([]Approval, error)
  ExpireApproval(id string, at time.Time) (Approval, bool, error) // compare-and-set: true for the one caller that moved it
  SaveOutbox(Message) error
  Outbox() ([]Message, error)
}
```

Memory in the slice; **(v3)** DBOS on SQLite locally and Postgres in production, one store, after the compatibility spike (the v1.8.0 pure-Go SQLite driver is verified upstream).

### 4.2 The executor, per kind

Common: check envelopes; emit `STEP_STARTED` with `reads` (run-time value from `/map`) and `readsPartial`; on error retry per `retry`; on give-up apply `orUse`, else the class's `failed`, else `onFailed`, else stop; emit `STEP_FINISHED`; save; `cost.updated` when a cost came back; propagate `untrusted` by run-time reads with a conservative join (any untrusted read makes the output untrusted; an AI step's output is untrusted when any input was).

| kind              | Behaviour                                                                                               |
| ----------------- | ------------------------------------------------------------------------------------------------------- |
| `tool` (read)     | `/map` then `/execute`; `TOOL_CALL_*`                                                                   |
| `tool` (write)    | **(v3)** section 4.3                                                                                    |
| `ai`              | `/map`, then the model adapter (step 6) or `/fake`; validate; unwrap                                    |
| `parallel`        | goroutines; an optional child's failure yields `undefined`; a required child's failure cancels the rest |
| `gate`            | `/condition`; false emits `gate.stopped`, outcome `stopped`                                             |
| `approval`        | **(v3)** section 4.4                                                                                    |
| `wait`, `waitFor` | as v2; shortened on fakes; durable with the store work                                                  |
| `notify`          | `/execute`; outbox; `notify.sent`                                                                       |
| `agent`           | inline plan with a child context and path prefix                                                        |
| `each`            | refused in the slice with a clear message                                                               |

**As built** (4 November 2026): an optional child's failure yields `undefined` except a gate that cannot be evaluated, which fails the run. A gate fails the run that way when it gives no usable answer, so the `gate` row's `stopped` holds only for a false. So does an agent, parallel or sequence step holding a gate whose own condition cannot be evaluated, whatever that step's own settings (FR-51).

**As built** (4 November 2026, change 01M6K6D6H9B7D6HW3JH5ZRXY5A): the `parallel` row's cancel no longer reaches a child holding a gate, in its steps or fallbacks at any depth, so a gate's answer decides whatever order the children finish in. Such a gate still stops on the run's own cancel and its worker deadline, and one that never answers counts as unread. A group's outcome reads its children in plan order: an unknown write parks first, then a gate's false, then a gate that gave no answer, then the first ending of a child's own, then a child the group only cut off, which is marked `cutOff` in the saved results and keeps that mark on a resume. A retry the cancel interrupted in its backoff also counts as cut off, and a sub-agent cancelled while asking for its output yields to the real failure. The mark only ranks endings: when the run's own cancel cuts every child off, one of them still speaks for the group and the run fails. A group that failed with a gate it never reached fails the run with no further sends, past any `optional`, `orContinue` or `orUse`, unless the gate sits under a skipped step or only in a fallback that had no reason to run. No write in the group starts after a sibling failed or stopped, at any depth, fallbacks included. A write already in flight when a sibling fails cannot be called back, which is a stated limit: in a child with no gate it was sent once, the cancel aborts the request, and the write and the run park for a person to settle; in a child holding a gate it completes and the run ends failed. A notify step is not a write, so the no-start rule does not cover it. A resume puts back the saved keys of the children of a group that failed, a fallback's answer under its step's key, running nothing and asking the worker nothing.

### 4.3 Writes **(v3)**

1. **Intent first.** Before dispatch the runtime mints an operation id (`op_` plus a digest of the run and the step path, as built since 30 December 2026) and persists it with run id, step path, attempt, tenant, provider account, tool, release digest and the canonical argument digest. Every attempt of the same intent reuses the id; a new intent (another step, another iteration, another run) gets a new one; a changed digest under the same id is refused. The developer writes nothing.
2. **Unique rule.** If the tool declares `unique`, the store claims the key for this operation id before dispatch; a second claim fails the step with "already done once for order 1042".
3. **Dispatch.** The operation goes `pending` to `sent` (event `write.sent`) before the request leaves; `done` or `failed` when the answer is recorded.
4. **Unknown.** On recovery every `sent` operation without a recorded answer is classified `unknown`: it may have reached the provider. The runtime never continues past, retries freely, or falls back from an `unknown` write. It resolves it, in order: (a) a same-id retry, only when the connector declares `idempotency.supported` and the id is within `retention` (this is the supported reconciliation path, so "never retry unknown" and "safe same-id retry" do not conflict); (b) `reconcile(op)` through `/reconcile`, where an empty or eventually consistent answer is "still unknown", not "no effect"; (c) parking the run (`run.parked`, status `parked`) with the facts in the console's inbox for a person. `write.reconciled` records how it was resolved.
5. **Fallbacks.** A fallback write (`orUse(ManualRefund)`) runs only after a `failed` outcome, never after `unknown`.
6. **The view** shows "outcome unknown, reconciling" in amber, never a red failure followed by a second attempt.

### 4.4 Approvals **(v3)**

1. If `condition` is set, evaluate it; false saves `{ approved: true, skipped: true, ...shown values }`.
2. **Bind the action.** When the approval `binds` a write step, the runtime maps that step's full input now (mappings are pure, so mapping twice is safe), mints the write's operation id, and binds: the canonical digest of the whole input, the operation id, tool, release digest, tenant, requester, expiry and policy version. The approver sees `show(c)` as the friendly projection and the full proposed input in the details of the confirm page.
3. Create the approval; emit `approval.requested`; write a message per `via` channel to the outbox; `STEP_FINISHED` `waiting`; block until `count` answers, a decline, or `within`.
4. **Answers.** First valid answer wins **per approver slot**; N of M counts distinct authorised identities with role eligibility; the same person in two channels counts once; atomic compare-and-set; single-use expiring tokens; re-approval after a material edit. A change to a `canChange` field reruns the approval's conditions (120 to 1,200 is a new decision; an edit that removes the apparent need for approval is still rerun, never inherited). `approval.bound` records the final bound digest.
5. **Execute-time check.** When the write step runs, the runtime maps its input again and refuses the write (`approval.refused`) unless the digest matches the bound one, allowing differences only in `canChange` fields and only to the approved values. Authorisation is consumed atomically per operation id; legitimate recovery attempts of the same id are allowed.
6. The view shows proposed and approved values and, when they differ, both.

### 4.5 HTTP API

`GET /api/agents`, `POST /api/runs`, `GET /api/runs/{id}`, `GET /api/runs/{id}/events?from=`, `GET /api/approvals`, `POST /api/approvals/{id}`, `GET /api/parked` **(v3)**, `POST /api/parked/{id}` **(v3, a person resolves an unknown write)**, `POST /api/events` (deliver an outside event, local only), `GET /api/outbox`, `POST /api/reload`, `GET /`. MCP binds to localhost by default **(v3)**.

### As built (3 November 2026)

Built against the stub worker, with a real worker since 5 November 2026 (section 3.5), with the packages above, plus `bind` and `schema`, with `store/memory`, `worker/wire` and `worker/workertest` beneath theirs. Where the build differs from this section, or leaves part of it for later:

- **Writes (4.3).** There is no recovery pass. An unknown write takes a same-id retry when allowed; then, when the step declares `reconcile`, the engine asks the worker's `/reconcile` once, within the step's timeout; then the run parks. Only the outcome `done` settles the write, with `resolvedBy: reconcile`; any other answer, an error or no answer in time parks the run and opens no fallback (30 December 2026). A live connector tool's call does not pass the worker, so it is not asked and parks. A retry the guard refuses, such as one with a changed digest under the same id, parks the run too, with the operation back at `unknown`, rather than ending the step (4 November 2026).
- **Approvals (4.4).** The name is taken as given and marked unverified, so there are no authorised identities, role eligibility or tokens. `within` was reported and not enforced until 5 November 2026; see the deadline entry below. A rerun condition is reported as `conditionHolds` on `approval.bound`; it does not stop the write. A failed binding approval refuses the write, and a skipped one holds it to what the skip recorded (see below). Tenant, requester and release digest are not bound.
- **Approvals, 4 November 2026 (4.4 point 4).** A raise above the proposed value is refused rather than being a new decision, and re-approval within a request is built: a change voids the earlier answers. Every answer names the `revision` of the values it saw, and a stale one is refused. Agreed values are kept on the approval, so an earlier change survives a reopening. A changed number stays between zero and the proposed value, and a number held as text passes the same limit; text with no digit in it has no limit. Text with a digit in it over an object or list is refused, since the object or list could hold a number those digits raise.
- **Binding (4.4), 4 November 2026.** An approval binds the step at the exact path, at each level from its own group outwards, and stops at an agent step. Only when no level has that path does it look deeper, and then it needs one match; two or none fail the approval. Both searches match only writes, and with two or more every candidate counts as bound, so the failed approval refuses each. The execute-time check resolves approvals the same way.
- **Fallbacks (4.3 point 5, 4.4 point 5), 4 November 2026.** A write fallback of an approved write is held to the approved values, on every field the approved input has, and is otherwise refused with `approval.refused`. A field of its own is not compared. The chain below the write is held to the same approval, and a failed or unanswered binding approval refuses the fallback too. A skipped approval holds the fallback to the input the skip recorded in the same way (change 01M6K6D6H9B7D6HW3JH5ZRXY5A).
- **Conditions and gates (4.2, 4.4), 4 November 2026.** A rerun condition that is malformed or cannot be evaluated fails the approval, and the bound write is refused; a rerun that answers false still does not stop the write. A gate that cannot be evaluated fails the run with outcome `failed` and no `gate.stopped`, whatever its `otherwise`, `optional` or `orUse`, wherever it sits: an optional or `orContinue` sub-agent or a parallel group around it does not carry the plan past it (D-01M6JTY1Y34QJX3YMGMC2P7176). The same holds when the unreadable condition is on an agent, parallel or sequence step holding a gate, except a gate only in that step's own `orUse`, and a false on that condition still skips the step (FR-51, D-01M6JXJ71FHQZGPMPTPGKEXP2W). A gate that answers false stops the run as the table says. A gate's outcome in a parallel group no longer depends on timing, and a gate never reached behind a failure fails the run (4.2 above, change 01M6K6D6H9B7D6HW3JH5ZRXY5A).
- **Approval condition after a failed step (4.4 step 1), 4 November 2026.** A false saves the skip only when no step in the run has failed so far, whatever the condition reads. Otherwise the approval goes to its approvers, with the failed steps under `baori.failedSteps` in the `shows` of `approval.requested`, named in the outbox message, and as `failedSteps` on the approval in `GET /api/approvals` and the answer's response; none of it is in what the person approves or the digest. A false on a group's or sub-agent's own condition still skips it, and a rerun false is unchanged (FR-52, D-01M6K15JPFEF379KNQ0NFN6XQV). A plan whose approval in a group with a condition binds a write outside that group no longer reaches a run: it is refused at load (change 01M6K6D6H9B7D6HW3JH5ZRXY5A).
- **A skipped approval binds (4.4 steps 1, 2 and 5), 4 November 2026, change 01M6K6D6H9B7D6HW3JH5ZRXY5A.** At the skip the guard maps the bound write's full input on the same context snapshot the condition read, and saves its digest with `skipped: true` in the step's saved result, read through `GET /api/runs/{id}`, and in no event. The write and its fallbacks meet the same execute-time check as an answered approval, and a value that differs, including one a later approver lowered, gets `approval.refused` with 0 sends; there is nobody to approve it again, so the exit is a new run. Where step 2 mints the operation id at the binding, a skip mints none: it is minted at the send, so refund streams stay identical event for event. Every way the skip-time binding can fail (no one write in reach, two candidates, `/map` failing, an input that is not an object) fails the approval with 0 sends. The digest ties the skip to the send and does not prove the false was true: a false from the worker can still let a large write out with nobody asked (TD-01M6KB1M5QFV59YJV1SDW6ZXWX).
- **Plan load (4.5), 4 November 2026, change 01M6K6D6H9B7D6HW3JH5ZRXY5A.** Every plan file is checked against the contract's `plan.json` at start-up and on `POST /api/reload`, on its raw bytes, then by `Engine.Check`, which refuses a declared read (`reads`, `condition.reads`, `shows`, `unique`, a fallback's reads) of a sibling in one parallel group, `readsPartial` on a step in one, and an approval in a group with a condition binding a write outside it. A refused file replaces its earlier good version and blocks only that agent, with 422 on `POST /api/runs`, including a file that cannot be read as a plan; runs already started finish on the plan they started with.
- **Approval deadline (4.4 step 3), 5 November 2026, change 01M6NMPKCAZH3ZXR5FAAFA6Z0N.** `within` is enforced. `ExpiresAt` is stored at creation as now plus `within`, a reopen does not touch it, and the fakes-mode wait shortening never reaches it. An approval with no `within` never expires. `Engine.WatchExpiry` sweeps once a second, and a late answer triggers the expiry at once, so a run stops up to one second late and an answer in that second is still refused. Every answer at or after the deadline, approve or decline, first or repeated, gets 409: `approval <id>: the time to answer ran out at <RFC 3339 UTC>, and the run stopped`. The refusal wins over a stale revision or a raised amount. The run ends `stopped`, with reason `otherwise.reason` or else `no answer within <within>`, 0 sends, and exactly one `approval.expired` before its `STEP_FINISHED`. The agent's `onFailed` alert channel gets one message; an agent with no alert channel tells nobody. `remindAfter` and `escalateAfter` stay unread (TD-01M6NTKRAX4XFX7TXPFBR7B7H4). `approval.requested` and `approval.expired` carry `expiresAt` in milliseconds, and `GET /api/approvals` carries it as RFC 3339.
- **Reminders and escalation, 9 November 2026, change 01M6ZGW5SP7XX01WPTVYTR2DFK.** `remindAfter` and `escalateAfter` are read on the expiry sweep: each comes due once from creation, not shortened on fakes, and writes `approval.reminded` or `approval.escalated` with a message on the approval's own channels. Escalation names `escalateTo` and adds no approver. TD-01M6NTKRAX4XFX7TXPFBR7B7H4 is closed.
- **A false the guard can check (4.4 step 1), 5 November 2026, change 01M6NMPKCAZH3ZXR5FAAFA6Z0N.** The compiler writes a simple condition into the plan as `condition.check`, one read, one op and one literal, on approval steps only. `&&`, `||` and every other shape get none. The guard evaluates the check as data on the snapshot the false was given. Only its own false skips; its own true, cannot tell and no check all ask people, each with its own sentence under `baori.falseNotTrusted`. With `>` or `>=`, every JSON number in the bound write's mapped input is held to the line, and a crossing asks. A read holding outside content asks. A true asks as before, and groups, sub-agents, gates and the rerun condition are unchanged. A run that used to skip can now end stopped at a deadline with nothing wrong in it. What stayed open then was TD-01M6NTKQPM705NT2X6K7FVV01V, closed by the next entry.
- **The value-seen rule (4.4 step 1), 5 November 2026, change 01M6PK1RMJMKXPXG5DJE1J9EYT.** After the line rule, a false that would skip an approval binding a write stands only when every leaf of the bound input is strictly equal to a leaf of the context the false was given, and no number in it is below zero. Otherwise the approval asks, naming the field and the value. A computed value the context does not hold always asks, which is a stated cost: a project mapping cents from an amount asks a person. A false on an approval with no `binds` asks. A write no approval binds is refused with `approval.refused` beside an approval in a parallel group with no answer yet, whatever that approval's check (D-01M6PVBY98YKS4CK21FN66GZEW), and when a number in it crosses the line of an upper check earlier in plan order that was skipped or failed. These refusals fail the run rather than ask. A read under a write's path is held to the line of that write's skip. What stays open is in TD-01M6PS23KMSZ2X5NFE6V9VJV53, which does not complete the milestone: that stays with step 4.
- **No write leaves behind a skipped approval, 9 November 2026, change 01M6ZF2X4J0QWKDXHYKVDCWEK8.** By the owner's ruling D-01M6ZF33EQJEYSTNWR43H4FD3N, in live mode a false never skips asking: the approval goes to its approvers with the sentence that the guard is live. In both modes a skip clears only the write it binds. Any other write after an approval skipped by its own false or a group's false is refused whatever it holds, and a write fallback is refused when every approval binding its origin was skipped. On fakes a lying tool result and a wrong value already in the data still clear a skip. A step declared as a read that writes still runs, in TD-01M6ZFH7QSHCN0Y1YAJRGKY1FB. TD-01M6PS23KMSZ2X5NFE6V9VJV53 is closed.
- **API (4.5).** `POST /api/parked/{id}` takes the run id and must name the write in `operationId`. Every POST needs `application/json`, cross-origin POSTs are refused, and a non-loopback `Host` is refused unless `--allow-remote` is set.
- **Refusals.** A refused step is `refused` in the store and `failed` on `STEP_FINISHED`, since 2.3 has no such status.

Each choice is in `docs/decisions-during-build.md`.

## 5. The living view

As v2, plus **(v3)**: a "reads may be incomplete" marker on steps with `readsPartial`; "outcome unknown, reconciling" in amber; parked runs in the inbox next to approvals; proposed and approved values side by side on the approval card; the fakes-mode badge says exactly what the run can reach; explain mode and `baori explain` as in decision 44.

**As built** (6 November 2026): `packages/view`, a Vite, React and TypeScript bundle in `static/`, served by the guard with `--view`. New routes are `GET /assets/`, `GET /api/runs`, `GET /api/agents/{agent}` and `GET /api/workers`, and `POST /api/reload` can name a worker. A plan's digest is the sha256 hex of the file's bytes. See [the view's technical page](../modules/living-view/features/view/technical.md).

## 6. The dev command and the milestone

As v2. The milestone claims what it proves **(v3)**: the flow compiles to the plan, plays on fakes, pauses for an approval, continues with a changed amount, within 60 seconds. It does not claim safe recovery or race-free approvals; those claims open when their tests pass in step 7.

## 7. Tests that define done

| Package      | Tests                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| contract     | the examples validate (v2.1); the plan uses only what the manifest declares; unknown fields refused; the event log validates in order                                                                                                                                                                                                                                                                                                                                                    |
| baori        | wiring by name; `reads` recording and the adversarial fixture suite (short-circuits, closures, spreads, JSON.stringify, helpers) with `readsPartial` as the expected result **(v3)**; the purity rule fires on I/O in a mapping **(v3)**; the compiler turns the refund classes into a plan deep-equal to the example; declaration errors; defaults never widen; one-field unwrap and the growth note; `.orUse` compiles inline; time verbs; driver discovery without execution **(v3)** |
| runtime (Go) | the example plan decodes; the executor on a stub worker: order, parallel with an optional failure, gate stop, approval wait and answer with a change, execute-time refusal on a changed hidden field **(v3)**, fallback used only after `failed` **(v3)**, write-ahead operation id and `write.sent` **(v3)**, unique claim refused twice **(v3)**, wait shortened, waitFor delivered, costs add up, events numbered and valid; SSE replay; resume from the store                        |
| view         | layout snapshot; the reducer over the example log, including `unknown` and `parked` states **(v3)**                                                                                                                                                                                                                                                                                                                                                                                      |
| acme-shop    | the four samples end as expected                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| end to end   | the 60-second script                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |

## 8. Claims and their gates **(v3)**

| Claim                                                                                                         | Opens when                                                                             |
| ------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| Plays with no key; approve with a change                                                                      | the milestone                                                                          |
| Safe recovery: crash before send, after send before record, after record, each with exactly one ledger effect | step 7, the crash series on DBOS                                                       |
| Race-free approvals: two channels, two workers, one request; the same person twice counts once                | step 7                                                                                 |
| No external effects in fakes and playback mode                                                                | step 8, the sandbox                                                                    |
| Keys cannot leave the guard; outbound fenced                                                                  | step 8, the threat model and the fence tests                                           |
| Hard budgets under parallel calls                                                                             | step 6, whole-call reservation (input, bounded output, declared charges, pinned rates) |

## 9. After the slice

The DBOS compatibility spike on SQLite and Postgres; whole-call budget reservation; the threat model, sealed namespace and sandbox profiles (CA certificate in the worker, keys in the guard); release retention with distinct retry and migrate operations; the wake-up scheduler for scale-to-zero; `--ignore-scripts` by default for driver packages; the per-adapter capability table for wrap mode (AI SDK first); the TS and Go validator parity tests; the usability (8 of 10) and own-task retention (5 of 10 at day 14) gates before the public launch.
