# Baori: requirements

Version 1.4, 25 November 2026 (v1 revised after two outside validation rounds, see section 17; the launch scope added, see section 18; the memory and knowledge contracts designed, see section 19; the AI First work added as Phase I, see section 20). One self-contained document of what Baori is, what it must do, how it must feel, and what is built first. Written so that a reader with no other context, person or AI, can stress test it. It states requirements and decisions, not research.

## 1. What Baori is

Baori is an open-source framework for building and running AI agents in production, written in TypeScript by the developer and run by a Go runtime the developer never sees. It follows the Laravel philosophy: the nicest to use, secure without thinking about it, taught warmly, with a loud and happy community, and the framework an AI reaches for when someone asks it to build an agent.

A baori is a stepwell: steps that lead people down to something powerful and essential. Baori gives developers understandable steps to reach the power of AI.

The business goal is to become the default way to build an agent, the way Laravel became the default way to build a PHP application. Revenue follows the standard. The first paying customers are regulated European organisations (DORA, NIS2, the AI Act, GDPR) who need proof that their agents are under control; they are the first revenue, not the audience. The audience is every developer and every team.

Three working names: the framework is **Baori** (baori.ai, npm `baori`, GitHub `baori-ai`); the paid platform is **"Forge"** until named; the demo application is **Acme Shop**.

## 2. The governing principle: more code, less AI

Software is already written mostly by AI and soon almost entirely. So AI must be made cheap and predictable. Everywhere in Baori, in the agents that run in production, in the framework itself, in how agents are built, in the docs and the generators: if code can do it, code does it. AI is used only for judgment, language, or real ambiguity that code cannot decide. Every AI use is justified against a code baseline, bounded by a budget, and measured in tokens and cost.

Consequences that are requirements:

- A plain-code step costs 0.00; the demo shows an agent that costs 0.00 per run next to one that costs a fraction of a cent.
- Build-time mappings are evaluated in a separate process under Node's permission model and must be pure; the compiler marks a step whose recorded reads may be incomplete, and the view shows it.
- Drawing, redrawing and playing the living view cost zero tokens.
- "Done" is always a test or a conformance suite passing, never a model saying so.
- Generators write every file with a known shape; AI fills in only the unique part.

## 3. The five qualities (the lens for every requirement)

1. **The framework carries the complexity.** The developer writes what is different; the framework guesses the obvious, checks the guess at build time, and asks only when the guess is not safe.
2. **The person enjoys writing it.** Fluent, short, readable code that reads like a sentence or a paragraph. Classes stay lean: define only what you override.
3. **Explainable to a non-coder.** A flow read aloud is a paragraph a support lead, a buyer or an auditor understands. The living view shows the same paragraph as a picture.
4. **Predictable for AI, clear to a human.** The API is shaped so the model's first guess is the correct code and the human's first read is the right meaning. Grammar is the key.
5. **Secure by default, invisibly.** A guard sits under every agent; nobody configures it; forgetting a setting can never open something.

## 4. Nothing new to learn

A developer learns three things: a **step**, an **agent**, and **`agent.yaml`**. Everything else is what they already know: TypeScript, Zod (or any Standard Schema library), npm, JSON Schema, Docker, Postgres, OpenTelemetry, MCP, OpenAI-compatible APIs, Agent Skills.

## 5. What the developer writes

### 5.1 Steps are classes

Every building block is a class that extends a base class. Settings are properties; the work is a method. A step file reads top to bottom with nothing else in it.

| Base class     | Owns                                                                                                                                                                                                                                                                                              | Grammar of the name                                                                                            |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| `Tool`         | `input`, `output`, `access` (`read` by default; `write` must be written down), `run`, optional `failed`, optional `reconcile(op)`, optional `unique` (a business rule: at most one of this write per these fields, ever), `key`, `service`, `secrets`, `tries`, `backoff`, `timeout`, `untrusted` | verb plus object: `LookupOrder`, `IssueRefund`                                                                 |
| `AiStep`       | `input`, `output`, `model` (a tier or a pinned model), `prompt`, `skill`, `budget`                                                                                                                                                                                                                | verb plus object: `ClassifyTicket`, `DraftRefundReply`                                                         |
| `CodeStep`     | `output`, `run`                                                                                                                                                                                                                                                                                   | verb plus object: `CheckPolicy`                                                                                |
| `Approval`     | `approvers`, `count`, `via`, `canChange`, `show(c)`, reminders, escalation                                                                                                                                                                                                                        | the decision asked: `LargeRefund`, `FourEyes`                                                                  |
| `Notification` | `via`, `only` (data classes), `toSlack(c)`, `toEmail(c)`, one method per channel                                                                                                                                                                                                                  | what happened, past tense: `RefundIssued`                                                                      |
| `Event`        | `source`, `payload`                                                                                                                                                                                                                                                                               | what happened outside, past tense: `CustomerReplied`                                                           |
| `Agent`        | `input`, `output`, `flow()`, `unique`, `queue`                                                                                                                                                                                                                                                    | the matter handled, a noun: `Refund`, `Complaint`; a sub-agent doing one job keeps the verb form: `FraudCheck` |

No prefixes or suffixes: the base class says what a thing is, so `LookupOrderTool` and `RefundAgent` are wrong by one word. The grammar is preached (docs, stubs, a lint warning, a suggestion in the make commands), never enforced.

Three-line classes are the norm:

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

Every other property has a default from the environment: the framework first, then the project's config, then `agent.yaml`, then the class, then the flow line. Defaults never make something more permissive: hosts, data classes, risk, access and budgets default to the narrower choice.

### 5.2 The agent is the flow, and nothing else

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

Read aloud: "Classify the ticket. Stop unless it is a refund, otherwise hand it to support. Look up the order and, if you can, the customer. Check for fraud; stop unless it looks clean. Over 100 euros the large-refund approval, within two days; over a thousand, four eyes. Wait ten minutes. Issue the refund, two tries, or fall back to a manual refund. Draft the reply, or use the template. Tell the team. If anything fails, alert the support channel."

Rules of the flow:

- Each line is one step. A modifier applies to the step on the line before it.
- A step's key comes from its class (`key = 'customer'`, default the camelCase class name); `c.customer` is its output in later steps. `.as('...')` renames once.
- Inputs are wired by name at build time: no mapping when the step's input is the same schema as an earlier output, or when every field it needs exists by name in the context. When the guess is not safe the build stops with a sentence ("ProposeCompensation needs risk: name the field after the step, or give it with .with((c) => ...)"). `.with((c) => ...)` is the explicit mapping. A wire is never guessed silently wrong. The output is wired the same way; `.output(...)` only for renames.
- An AI step's one-field output is unwrapped: `ClassifyTicket` returns `{ type }`, so `c.type` is the value.
- A gate's key and its label come from what it reads: `.stopUnless((c) => c.type === 'refund')` is "unless type is refund", key `unlessType`.
- Simple approvals and notifications need no class: `.approval('support-lead')`, `.notify('#support')`, `.notify('legal@acme.example', 'High-risk complaint')`, `.alert('#support-ai')`. The driver is picked from the target's shape (an address is email, `#name` is the chat driver), the channels from the project's defaults. A class only for `show`, `canChange`, several approvers, several channels or rich messages.
- Conditions take an optional human label first: `.when('risk is not low', (c) => ...)`; otherwise the label is derived.
- Settings are verbs: `.tries(2)`, `.optional()`, `.when(...)`, `.within...`, `.after...`. The object form stays for full overrides.
- Time reads like Carbon, one family, English grammar in the singular: `.withinMinutes(30)`, `.withinHours(2)`, `.withinDays(2)`, `.withinAMinute()`, `.withinAnHour()`, `.withinADay()`, `.within(2, 'days')`; `.afterMinutes(5)`, `.afterAnHour()`; `.waitMinutes(30)`, `.waitAnHour()`, `.waitUntil(date)`; `.remindAfterHours(4)`, `.escalateAfterADay()`. Duration strings are not part of the flow API; they stay in `agent.yaml`, where YAML has no functions.
- Mappings are functions, never strings. `access = 'write'` stays mandatory. `.when`, `.tries` and `.optional` stay explicit because they are decisions.
- `.parallel` keeps its name because it is what every developer and model guesses first.

### 5.3 The flow vocabulary

| Pattern                       | Form                                                                       | In the first slice                       |
| ----------------------------- | -------------------------------------------------------------------------- | ---------------------------------------- |
| Chain                         | one line after another                                                     | yes                                      |
| Dependent                     | the next step reads `c.<key>`                                              | yes                                      |
| Parallel, all required        | `.parallel('id', [step(A), step(B)])`                                      | yes                                      |
| Parallel or chained, optional | `.optional()`: a failure gives `undefined`, the flow goes on               | yes                                      |
| Skip                          | `.when(cond)`: run only if true, else skipped                              | yes                                      |
| Gate                          | `.stopUnless(cond)` then `.orHandOver(to)`, `.orStop(reason)`, `.orUse(x)` | yes                                      |
| Approval                      | `.approval(Class or 'role').when(...).within...`                           | yes                                      |
| Approvals in order            | two approval steps; the second reads the first's answer                    | yes                                      |
| Any N of a group              | one approval with `count`                                                  | yes                                      |
| Escalation                    | inside the approval step: reminders, `escalateTo`                          | after the slice                          |
| Delay                         | `.afterMinutes(5)`                                                         | yes                                      |
| Pause                         | `.waitMinutes(30)`, `.waitUntil(date)` as a visible step                   | drawn in the slice; real with durability |
| Wait for an event             | `.waitFor(Event, match).withinDays(3).orContinue()`                        | drawn in the slice; real with durability |
| Sub-agent                     | `.step(FraudCheck)` where `FraudCheck` is an `Agent`                       | yes                                      |
| Group with one rule           | `.group(...)`                                                              | after the slice                          |
| Over a list                   | `.each(...)` with concurrency                                              | after the slice                          |
| Race, first wins              | `.race(...)`                                                               | later                                    |
| Branch                        | `.branch(...)` one of several paths                                        | later (chat routing uses it)             |
| Repeat until, capped          | `.repeat(...)`                                                             | later                                    |
| Fallback                      | `.orUse(...)`                                                              | yes                                      |
| Undo (saga)                   | `undo` on write tools                                                      | later                                    |
| Unique run, debounce          | `unique`, `debounce` on the agent                                          | after the slice, later                   |
| Rate limit, breaker           | on tools                                                                   | with the guard                           |

Not added on purpose: arbitrary graphs with edges, and steps that wait on other steps by name inside a parallel group. If B needs A, B comes after the group. One rule beats a dependency language.

A step never contains a sequence of its own. Anything after something else is the next line; anything at the same time is `parallel` or `count`.

### 5.4 Failure

Three places, each with one job:

1. **Inside the step:** how hard it tries (`tries`, `backoff`, `timeout`).
2. **On the flow line:** what happens once it has failed, because the same step is vital in one agent and optional in another. The concept is `.orUse(...)`: run something else and put its output under the failed step's key, so the flow continues. It takes another step class, a parameterised built-in (`HandOver.to('finance')`), a small function, or a whole sub-agent. The words are sugar: `.optional()` and `.orContinue()` are `.orUse(nothing)`; `.orHandOver('finance')` is `.orUse(HandOver.to('finance'))`; `.orStop(reason)` is the default; `.orRetryLater()` parks the run.
3. **On the class:** `failed(error, c)`, the Laravel way, when the recovery belongs to the step.

Precedence: the flow line's `or...`, then the class's `failed()`, then the agent's `onFailed()`, then stop. Nothing written means stop. Continuing after a failure is a decision, so it is always written, in one word on the line. On stop, the run page shows steps up to the failed one, the failed one in red with the reason; a new run after the fix starts from the beginning. Resuming the ended run from the failed step, without redoing the earlier ones, comes after launch (TD-01MB4TND5DDMC2RESB7JJP7ZAB).

### 5.5 The manifest, `agent.yaml`

One YAML file next to the agent's code: what the agent is and what it may do. It reads like a permission slip. The manifest declares; the build checks the code against it (used but undeclared fails the build; declared but unused warns); the runtime refuses anything undeclared (default deny).

```yaml
# yaml-language-server: $schema=https://baori.ai/schema/agent.json
name: refund
version: 1.0.0
job: Decide whether a ticket is a refund request, check it, and issue the refund with a reply.
risk: medium # operational risk, not an AI Act category
owner: { team: support, alerts: { slack: '#support-ai' } }
entry: [http, mcp, webhook:zendesk]
tools:
  lookup-order: read
  issue-refund:
    access: write
    secrets: [PAYMENTS_KEY]
    approval: largeRefund # the approval binds this write's full input
    unique: [orderId] # at most one refund per order, ever
    idempotency: { supported: true, retention: 24h, scope: account } # written by the connector
steps:
  classify-ticket: cheap
  draft-refund-reply: { model: strong, skill: writing-refund-replies@1.0.0 }
agents: [fraud-check]
approvals:
  largeRefund: { approvers: [support-lead], email: true, canChange: [amount] }
notifications:
  refund-issued: { slack: '#support' }
secrets:
  PAYMENTS_KEY: { hosts: [api.payments.example] }
budget:
  run: { money: { amount: 0.05, currency: EUR }, steps: 20, time: 2d }
  month: { money: { amount: 200, currency: EUR } }
```

Sections: identity (name, version, description, status, owner), purpose (job, users, success, never, shape), risk (low, medium, high, with drivers), entry points, input and output, tools (access, service, hosts, secrets, scopes, identity, risk, approval, untrusted), AI steps (model, skill, prompt, budget), agents it may call, models (tiers to pinned models), data (classes in and out, region, retention, content capture), budget (envelopes per run and per month), approvals, notifications, secrets (names only, with the hosts each may be sent to), knowledge, memory, evals, compliance (AI disclosure, output marking), one metadata key for extensions.

Rules: validated against a published JSON Schema on every build, with TypeScript types generated from the same schema and editor autocomplete through the schema line; the risk level is operational risk (it sets defaults and never maps to an AI Act category); derived from code where possible, asked only where necessary; small and readable, never a Kubernetes file. Driver ids are keys, the Laravel way (`slack: '#support'`), never `channel:target` strings.

Naming: a short name in code (`refund`); a project namespace set once at install (`com.acme`, unverified locally); the full name formed by the build (`com.acme/refund`) for permissions, traces, packages and exports; the namespace proven once at first deploy or publish (GitHub sign-in or a DNS record) and signed into every release.

### 5.6 Schemas and data classes

Developers write data shapes with Zod or any Standard Schema library. The build turns them once into JSON Schema 2020-12; the guard checks every piece of data wherever it crosses a boundary. Each AI output gets a full schema the guard checks and a trimmed copy the chosen model accepts; the build warns with the fix when a schema breaks a provider's limits. Data classes (`public`, `internal`, `personal`, `secret`) are set per field (`.meta({ dataClass: 'personal' })`) and carried into the JSON Schema, so the runtime protects and the living view colours each field. An `untrusted` flag marks content from outside and stays on everything derived from it down the chain.

### 5.7 Testing

Fakes for every kind of step, keyed by class: `AI.fake(ClassifyTicket, { type: 'refund' })`, `Tool.fake(IssueRefund, fn)`, `Agent.fake(FraudCheck, output)`. In fakes mode every AI step needs a fake; tools run their own code against the project's in-process fake systems unless faked; channels land in a local outbox. Fakes mode is a boundary, by stage: in the first slice no keys are loaded, no connectors activated, only the shipped fakes are reachable, an ephemeral scratch directory is the only writable path, there are no child processes, and the guard refuses every outbound request; with the sandbox the promise becomes no external effects. A test fails if any fakes path reaches live I/O. Assertions read like English. Replay of a real run costs zero tokens. A failed run can be captured as an eval case with one command.

### 5.8 The project

```
agents/<name>/agent.ts, agent.yaml, samples.json (optional; samples are generated from the input schema by default)
steps/, tools/, approvals/, notifications/, events/, fakes/, prompts/, skills/
routes/agents.ts        ways in (after the slice)
baori.config.ts         project defaults (store, default channels, model tiers, memory keepDays per environment), optional
```

Nothing a user writes carries the brand name, so a rename never touches their code.

## 6. Packages, drivers and naming

- The core is the bare npm package `baori`. Modules live in it as import paths: `baori/store`, `baori/models`, `baori/notifications`, `baori/broadcasting`, `baori/logging`, `baori/tools`, `baori/testing`. Each holds the small contract every driver of that family implements.
- Every driver is its own package and repository, named module first, hyphen, driver: `@baori/notification-slack`, `@baori/store-postgres`, `@baori/model-anthropic`, `@baori/connector-jira`, `@baori/broadcast-pusher`. Surfaces keep plain names: `@baori/contract`, `@baori/view`, `@baori/console`, `@baori/auth`.
- Drivers are never imported. A driver declares itself in its `package.json` (`"baori": { "notification": "slack" }`); the core discovers installed packages at startup. Installing is registering. Code and `agent.yaml` name a driver by its short id only, unique within a family.
- A driver adds its fluent method (`.slack(...)`) through a type declaration that extends the chain; `baori dev` writes `.baori/drivers.d.ts` listing installed drivers, so it autocompletes as soon as the package is installed.
- Community packages mirror the pattern in their own scope: `@acme/baori-notification-telegram`. A tool from a connector package carries one prefix in `agent.yaml`: `jira/search`.
- Everything is a package, with a small core: authentication, mail, logging, every provider driver, every connector, every store, the console. The core exposes contracts and extension points so a thin integration for an outside service takes an afternoon.
- Each contract ships a conformance suite; a package passes it before it is listed; a verified badge is tied to the receipt.
- AI-guided package support: anyone with a package can say "support this with Baori", and a workflow (code scaffolds, reads the public API, generates schemas, fakes and docs; AI writes only the mapping and prose; the suite decides when it is done) makes it a Baori package.
- Other names: CLI `baori`, installer `npm create baori`, config folder `.baori/`, env prefix `BAORI_`, GitHub `baori-ai/baori` and `baori-ai/baori-app`, Go module `github.com/baori-ai/baori/runtime`, schema ids `https://baori.ai/schema/{plan,agent,events}.json`.
- Licence MIT, DCO sign-off, no CLA, the free parts never move to a source-available licence.

## 7. The architecture

### 7.1 Two languages, two layers

- **The framework (SDK)**, TypeScript: what developers and AI write agents with. Elegant, Laravel-like.
- **The runtime (the guard)**, Go: the program that runs those agents. Users install it, never write it; it ships inside the npm package as a binary per platform.

A later Python SDK and a PHP SDK for Laravel teams build the same plan; the engine does not change.

### 7.2 The compiled plan

An agent's classes, flow and manifest compile to one JSON plan (code, zero tokens). The plan is what the runtime runs and what the living view draws, so the view can never show what the agent will not do. The plan carries: steps in order with their kind, key, title (the sentence the view shows), reads (the context paths the step's mapping and condition read, recorded at build time by running them against a recording proxy), condition, optional, delay, fallback, retry, timeout, risk, untrusted, budget; per kind the schemas, service, hosts, secrets, access, model, skill, approvers, channels; sub-agents inline; budgets as envelopes; the failure action. A hand-written plan and the compiled plan of the same agent must be identical (a test).

### 7.3 The guard

Every agent gets a guard people never see. It holds all keys, makes every AI model call, and is the only way for the agent to reach anything outside. Tool code calling a web API gets a placeholder; the guard puts the real key in only on requests to the hosts `agent.yaml` declares for that secret, and blocks and logs anything else. Systems that cannot work through the key swap (databases, self-signing SDKs) are connected by the guard itself or get a short-lived, narrow credential for one step. The manifest is the rulebook, compiled into a plain default-deny check; company-wide rules (Cedar) later for enterprise.

The guard orchestrates: order, parallel, gates, approvals, waits, retries, budgets, events, storage. It never evaluates user code. Mappings, conditions and tool bodies run in a TypeScript worker, inside a sandbox (gVisor by default; a lighter sandbox on dev machines). The two talk through one typed contract (plain local HTTP in the first slice, Connect RPC over a local socket from one protobuf file after): `/map` (evaluate a step's input from the context, record reads), `/execute` (run a tool or code body), `/condition`, `/output`, `/fake` (fakes mode). AI steps belong to the guard: the worker maps the input, the guard calls the model (or the fake registry) and validates the output. Fakes and live follow the same path.

Honest limits, stated: the guard opens encrypted traffic to swap keys, so it is built on a proven proxy library and security-reviewed, with a written threat model and a supported protocol and SDK matrix; the worker may hold the guard's public CA certificate but never private keys or provider credentials; worker code can still send data to a host it is allowed to reach, so data rules work per host for code the runtime cannot see inside, and an allowed host is never proof of an allowed recipient, tenant or amount (those are bound in typed connectors and approvals); untrusted-content propagation joins labels conservatively by run-time reads and is containment, not information-flow proof; an injection can still change an answer within what is allowed. The promise is "we limit what a hijacked agent can do", with keys that cannot leak, data that cannot go to undeclared addresses, and risky writes that wait for a person.

### 7.4 Durability, writes and storage

Every piece of work is a saved step. Saved steps alone do not make a write safe: durable-execution steps run at least once, so a crash after the provider commits and before the checkpoint would repeat the write. Baori therefore treats every write as an operation: before dispatch the runtime mints an operation id and persists it (write-ahead) with the tenant, provider account, tool, release digest and a canonical argument digest; every attempt of the same intent reuses the id, a new intent gets a new one, a changed digest under the same id is refused. A write's outcome is `pending`, `sent`, `done`, `failed` or `unknown`. On recovery every `sent` operation without a recorded answer is `unknown`: it may have reached the provider. The runtime never continues past, retries freely, or falls back from an `unknown` write; it resolves it by a same-id retry only where the connector declares an idempotency contract and the id is within its retention, else by the tool's `reconcile(op)` (an empty or eventually consistent answer is still unknown), else by parking the run for a person. A fallback write runs only after `failed`. The living view shows "outcome unknown, reconciling", never a red failure followed by a second attempt. None of this is written by the developer. The claim "exactly one effect across a crash before send, after send and after record" opens only when those tests pass.

The executor is a pure interpreter over saved step results, so a crash or pause resumes at the next step at zero cost, and a retry within a run starts at the failed one. A run that ended is not taken up again at launch (TD-01MB4TND5DDMC2RESB7JJP7ZAB). Approvals and waits are durable sleeps that can last days. Storage the user never sets up: an automatic local database file on a developer's machine; Postgres in production for everything (results, waiting steps, approvals, schedules, spend, locks), built on DBOS (durable steps on Postgres), behind one store interface; Redis or a cloud queue later as a plug-in choice. Sensitive data encrypted at rest; retention per data class; erasure across runs, logs, memories and eval data; in the customer's cloud the database is theirs. Runs are pinned to the release they started on.

### 7.5 Budgets

Before an AI step the runtime reserves the whole bounded call cost atomically (rendered input tokens, bounded output, declared charges, at pinned rates) across the declared scope, settles to actual usage and reconciles late charges; unsupported charge types are refused under a hard cap. Envelopes inside envelopes. The top level always has the total (per run and per month). A step or group may have a smaller cap covering everything inside it. No step spends more than its envelope; unused budget stays for the steps after it; retries count; when a cap runs out the step stops and the step above decides. Time and step-count limits work the same way. Rate limits are shared per provider key across all copies of an agent.

### 7.6 The event stream

One event per step, in the AG-UI format (AG-UI names and fields unchanged, so existing agent chat screens connect; Baori's own events as `CUSTOM` with dotted names: `approval.requested`, `approval.answered`, `gate.stopped`, `wait.started`, `fallback.used`, `cost.updated`, `budget.stopped`, `data.flow`, `guard.blocked`, `notify.sent`, `agent.started`), each with run id, sequence number, W3C trace context and the step's title, so a log line reads as the flow does. It drives the living view, the run page and the client SDK; it leaves as OpenTelemetry (GenAI conventions) into the customer's own tools, and through broadcast drivers (a built-in zero-setup stream, a Pusher-protocol driver for Reverb, Pusher and Soketi, log and null drivers; Ably later).

### 7.7 Logging, broadcasting, notifications, approvals

Three small contracts in the core, the Laravel way. Every driver and channel is its own package. A notification is a step: retried, logged, rate-limited, keys held by the guard, personal data blocked from channels the manifest does not allow, drawn on the living view as a line out to the channel's logo. First-party channels: email, Slack, Microsoft Teams, WhatsApp; every other channel through the community, helped by `make:channel`, a tiny channel contract and its conformance suite.

Approvals: email is the first channel (it works with any hosting), linking to a confirm page served by the runtime's own console wherever the agents run, never a one-click approve, single-use and expiring, with sign-in for high risk; locally the email lands in the console's outbox. The console's inbox and run page are always available. Slack and Teams with buttons for low and medium risk; WhatsApp for low risk and customers confirming their own requests; high risk on the platform with sign-in, optionally two approvers. One request goes to every channel; the first valid answer wins per approver slot, N of M counts distinct authorised identities and the same person in two channels counts once; atomic compare-and-set, single-use expiring tokens, re-approval after a material edit. An approval of a write binds the whole action: the runtime maps the write's full input at approval time and binds its digest, the operation id, tool, release digest, tenant, requester, expiry and policy version; the approver sees `show(c)` as the friendly projection and the full proposed input in the details; at execute time the write is refused unless the digest matches, allowing differences only in `canChange` fields and only to the approved values, and a changed value reruns the approval conditions (120 to 1,200 is a new decision). People can approve with a change or a comment, and the changed values travel like any other step output; reminders, escalation and a timeout rule; every answer audited. Approval details load from the customer's own runtime into the approver's browser and are never stored by Eliyce.

### 7.8 Entry points and output

One front door inside the package: start a run with an input and an identity, get a run id and an event stream. Every entry point is a thin adapter: HTTP API, MCP server (for every agent routed `mcp` in `entries/`, so one URL pasted into Claude, ChatGPT, Cursor or n8n starts using it, with a key that may run it), signed webhooks, schedules, chat with intent routing (rules first, one small AI step on a cheap model choosing from a fixed list, then a person), the run page. Later: queues, inbound email, Slack and Teams bots, A2A. Ways in sit in the `entries/` folder, the Laravel router way; `entries:list` prints them; default deny. Output returns on the entry point that started the run, as the live stream, as a signed callback, or through a connector, always validated against its schema before it leaves.

Agent to agent: inside one package, an agent is a step (typed, in-process, one trace). Across packages only through the standard interface (HTTP, MCP, A2A), never shared memory, with input and output schemas and versions checked at build time. Every hop carries an identity and a short-lived signed token; permissions only shrink down the chain; labels (data class, untrusted) travel with the data; secrets never travel between agents; one budget and loop limit for the whole chain; one trace across every hop; approval gates on risky hops.

### 7.9 Embeddable both ways

Coming in: an agent made with another popular tool (Vercel AI SDK, Mastra, LangGraph.js, the OpenAI Agents SDK) runs unchanged as one step behind the guard, with keys out of code, locked outbound traffic, metered spend and a trace from day one, and is converted step by step when the team wants more. Agents in other languages run as their own container step over A2A or HTTP. Going out, generated by code: MCP server (default), A2A card, HTTP API, an OpenAI-compatible endpoint, a typed npm client, AI SDK and LangChain tool wrappers, an n8n node.

Two levels, an adoption ladder. **Level 1, Fence:** any existing agent with no rewrite: keys as placeholders, outbound fenced by host, path and method, MCP tools pinned, budgets per agent, risky writes held or refused, an agent inventory, a living view from telemetry. **Level 2, Governed:** agents built with Baori or converted: per-field data classes, durable approvals, hard per-run budgets, the full living view, full evidence.

### 7.10 Skills and prompts

Skills first, prompts only where a skill is not worth it. Skills follow the Agent Skills open standard, are versioned, carry evals per version and a benchmark, and only released skills are loaded, in stages. When a developer creates something in a coding host, the framework analyses it and recommends a skill, a prompt, plain code, or knowledge. Self-healing locally: a failing run becomes an eval case; the loop fixes and reruns (fakes, then replay, then real models); it stops honestly after repeated failure; a green run becomes the new version; healing can never lower the goal (delete cases, lower thresholds, widen permissions). In production, agents never rewrite themselves.

## 8. The living view (the north star)

Every agent is a living picture people can watch: dotted lines, real tool names and logos, the permissions each connection needs, and a play button that sends a request through it, animated, from the high-level design down to a single step. AI writes the agent; code draws the screen from the compiled plan, within a second of every save, at zero tokens.

Requirements:

- Drawn from the plan alone: one row per flow line; the step's title under its box; a gate diamond saying "unless type is refund"; an approval box saying who, by which channel, within how long; a clock box for a wait; a fallback as a small box behind its owner; dashed edges for optional; grey for skipped; dashed boxes for draft (from discovery), solid once built and tested.
- Lines that mean something: dotted for sequence, a frame for parallel, thin data lines from `reads` coloured by data class, the untrusted mark, a lock on every write tool and approval, the service badge (MCP icons where available).
- Play in three modes: fakes (zero tokens), replay of a real run (zero tokens), live. The ticket travels, boxes light up, data lines flash, the approval card opens (what is shown, Approve, Approve with a change, Decline, a comment), the cost meter and clock tick, the notification dot leaves to the channel, the result card shows output and total cost.
- Explain mode: every box shows its sentence, technical marks hidden, for showing a flow to a non-coder or a buyer. `baori explain <agent>` prints the same paragraph from the plan and puts it on the agent card.
- Two zoom levels: the application (entry points, agents, systems touched, data in and out, who may call whom) and the step (input and output shapes, retries, model, skill version and eval score, permissions, estimated cost, where each setting came from).
- One screen everywhere: local, staging and production are modes of the same screen; the deployment view (release stages, what changed, receipt, rollback) and the production view (live numbers per step, runs as timelines, approvals, health, spend) live inside it. A retry from the failed step of an ended run comes after launch (TD-01MB4TND5DDMC2RESB7JJP7ZAB).
- Building from the screen writes real code through the make commands; editing code redraws the screen; code stays the source of truth (editing structure on the screen is v2).
- The marketplace plays the same picture on every listing, with fakes and sample data only; it doubles as the buyer's permission screen and exports as an animated preview.
- Visual debt watch: a build warning when a flow has more than 15 main steps or more than 5 side by side, suggesting a sub-agent. It counts steps, not rows of code.

## 9. Developer experience

- `npm create baori`: four questions, each with a default and a flag (starter: headless by default, chat screen, Slack or Teams bot, wrap my existing agent; model: none yet, runs on fakes; notifications; install docs and skills into the coding host, yes by default). Silent defaults: a local database file, tests, Paqad onboarding, the docs MCP and skills in the host.
- One dev command: compiles every agent, starts the runtime, the worker and the living view at one URL, watches and recompiles within a second, registers the application as an MCP server in Claude Code or Codex, and can use the MCP connectors the host already has. First run playing within about a minute, with no key.
- Make commands and stubs, the Artisan way: `make:agent`, `make:step`, `make:tool`, `make:approval`, `make:notification`, `make:event`, `make:channel`, `make:skill`, `make:eval`, `eval:capture`, `make:package`, `stub:publish`; commands chain with flags; the living view calls the same commands. Generated files are drafts until their gates pass.
- One guided ship command: creates, configures and deploys, ending with a curl command and a fresh API key, an MCP URL to paste into Claude or ChatGPT, and a link to the run page. Live in 15 minutes, first output 5 minutes later.
- Docs: an API reference generated from the code and warm guides that teach by showing; each package carries both; the docs published as a versioned bundle; a docs-search MCP so any AI in any host looks up the right, version-correct answer; a setup page written for AI agents; `AGENTS.md` and `CLAUDE.md` in every project; skills for the coding hosts. The AI must cite Baori: an API shaped so the model's first guess is correct, and an AI build success rate measured across Claude Code, Codex and Gemini CLI as a release gate.
- Error messages read like sentences and say the fix.
- Paqad (Eliyce's AI delivery tool) is first-party and on by default in every project, and removable with one command; nothing in Baori depends on it being present.

## 10. Production

- Packaging: the user gets a package, not a language. One output: an OCI image (Go runtime plus compiled agent code, no Dockerfile to write) plus the manifest, the compiled plan and the eval receipt. Every image exposes the same interface: invoke, health, the event stream, an MCP server. Hardened by default: not root, read-only, one port, secrets injected by name, network locked to declared hosts, signed and unchangeable images tagged by version, Intel and ARM. The image still holds a shell at launch; one without a shell comes after it (TD-01MB4TNHX1TE1NYNVZD7TV963C).
- Targets that run it take the image (Docker host, Kubernetes, Bedrock AgentCore, Cloud Run); targets that call it (n8n, Zapier, Make, Slack, Claude, ChatGPT) take the endpoint plus a generated connector. Docker first; a compose setup for a single server; Kubernetes later.
- Deployment settings live on the platform, set through deploy questions or the dashboard, no file to write; local proposes, production decides; every change is part of a release, restored by a rollback, audited; an optional export file for teams who want settings in Git; environments production and staging, previews later. In the deployment settings the server's memory is called RAM, so the word Memory keeps one meaning (section 19).
- Default: one container per agent with all its steps; a step gets its own container only when heavy, risky, needs other software or must scale alone; packaging is a deploy-time setting.
- Scaling: a pool of workers per container; more containers per line of work; scale to zero when quiet.
- Caching: prompts laid out for provider prompt caching; read-only step results cached per tenant and data class; schemas warmed at deploy; replay and fakes at zero tokens.
- Compliance: EU AI Act Article 50 disclosure on by default for person-facing agents, recorded in the manifest and shown at first interaction; machine-readable marking of generated output; retention and erasure per data class; evidence packs for DORA, NIS2, the AI Act and GDPR.

## 11. The platform ("Forge", paid) and the business line

- Free and open source: the guard at both levels, the framework, the local console, single-team self-hosting.
- Paid, per governed agent per month: company sign-in and provisioning, approval workflows across channels, audit retention and export, evidence packs, the managed control plane in the customer's own cloud with a service level. Services: rollout and agent building by Eliyce with Paqad.
- The console (living view, run pages, approvals, API keys, connections, secrets, budgets and spend, audit log) is one installed package: locally with no login, self-hosted with sign-in, inside the platform with the platform's sign-in. Roles owner, builder, approver, viewer on by default. A sign-in package with no screens (people, teams, roles, two-factor, passkeys, trust my app's login) and API keys with named permissions.
- Agents never run on Eliyce's infrastructure. Hired agents from the marketplace run in the buyer's own environment; install feels like a phone app permission screen; a proof of concept has limits the runtime enforces. The marketplace itself comes after the first year; listings on existing marketplaces first.
- Proof before the first enterprise deal: an ISO 27001 roadmap, an independent penetration test, SBOM and signed releases, a data processing agreement, a DORA addendum, one named reference customer.

## 12. Evals and cost in numbers

Three numbers per agent everywhere: does it work (reliability), what does it cost (per run), is it safe (guard checks passed). An AI step or skill must beat no AI; reliability by risk level (pass^3 at 0.8, 0.9, 0.95; high risk still needs approval); chat routing at least 95 percent right; output shape 100 percent valid after repair. Test cases start with ten from the discovery success criteria and grow from real failures and approved production samples; graded by code first, a model only for wording. Cost per run against the budget; the cheapest model that passes, chosen once and pinned; zero-token runs shown; a cost rise over 20 percent without a quality gain blocks a release. Setup tests gate releases: playing within 60 seconds once dependencies are installed, a fresh install within 3 minutes, live in 15, first output 5 minutes later. The guard attack set must pass on every release. Gates only where we control the outcome; overrides only by a named person with a reason, recorded and visible.

## 13. The demo application: Acme Shop

A support desk for a made-up webshop, entirely on fakes, no key, no account, no mail server. Inside: a support chat with intent routing; the refund agent (parallel lookups, a fraud-check sub-agent, approval over 100 EUR, two approvals over 1,000 EUR, a guarded write, a skill, a notification); an order status agent with no AI at 0.00 per run; a complaint workflow made of agents; a nightly report; ways in by chat, Zendesk webhook, HTTP and MCP; approval emails in the local outbox linking to the console's confirm page, approve with a change or a comment, reminders and escalation shortened to seconds.

The wow moments, in order: alive in one minute with no key; you see it think (a rule routes at zero tokens, a vague message costs a fraction of a cent, an unplaceable one goes to a person); a person stays in charge (a 140 EUR refund pauses, approved with 120, the run continues with the change; 1,200 EUR needs two people); the guard stops an attack live (a hidden instruction in a ticket: the ticket is marked untrusted, the refund held for two approvals, the email to an undeclared address blocked with a red lock, the attempt audited); the 0 EUR agent; change it by talking while the living view redraws; use it from Claude as an MCP tool; break it and fix it (retries, a failure at step 5 with the reason, one command turns it into a test, the loop heals it); live in 15 minutes. A guided tour plays the first five in about five minutes and, recorded by code, becomes the website video and the marketplace preview.

## 14. The first slice and its milestone

The spine: an agent written in TypeScript compiles to a plan; the Go runtime runs the plan on fakes through the worker; events stream out; the living view draws and plays it. No model key, no sandbox, no database server, no deploy.

Order: the contract (the plan schema, the manifest schema, the event schema, each with one hand-written refund example; these exist and validate); the SDK (base classes, the flow builder with every modifier, the conventions, the recording proxy, driver discovery, the compiler; done when the refund classes compile to a plan identical to the example); the worker and the fakes registry; the Go runtime (standard library only, a memory store behind the store interface, the executor per kind, HTTP and SSE, against a stub worker); the living view with explain mode; `baori dev`, `baori build`, `baori explain`; the Acme Shop example with the refund and fraud-check agents.

**The milestone:** `npm run dev` in the example, press play on the "140 EUR refund" sample, watch the ticket travel, approve with amount 120, the run finishes with amount 120; the time from the command to the first step starting is under 60 seconds (expected: a few seconds). The milestone claims what it proves: play with no key and approve with a change. Safe recovery (one effect across a crash before send, after send, after record) and race-free approvals are claims that open when their tests pass in step 7; no external effects in fakes mode opens with the sandbox in step 8.

The demo gains a tenth moment: kill the runtime after the fake payment ledger commits, restart, and prove exactly one refund.

Then, in order: model adapters with keys held in Go and budgets with hard stops; durability on DBOS and approvals by email with the outbox and the confirm page; the outbound fence, placeholders and the sandbox, with the attack demo; MCP in and out, the routes file and entry points, the host dev command; the demo application complete, make commands and the installer, the setup page for AI agents, the docs MCP and skills; data classes across steps, telemetry, Article 50 marking, retention; the hardened image and one-server deploy, the scorecard and the setup test as gates; the launch assets. A demoable framework, launched publicly, in 60 to 90 days.

## 15. Fixed decisions a stress test should respect

- TypeScript for the framework, Go for the runtime; the platform in Laravel.
- Steps are classes; the agent is the flow; defaults from the environment; defaults never widen a permission.
- The manifest is YAML, risk has three levels, data has four classes, exports are the agent card, the A2A card and MCP server.json.
- Durability by saved steps on DBOS and Postgres, not a Temporal-style sandbox.
- The guard is Go, outside the worker's sandbox, holds every key and makes every model call.
- The living view is the test for every feature: if it cannot be seen and trusted there, it is not finished.
- More code, less AI, everywhere.
- Drivers are never imported; one package per driver; `@baori/<module>-<driver>`.
- No arbitrary graphs; the chain, parallel, branch and each cover every real case.
- Nothing new to learn beyond step, agent and `agent.yaml`.
- MIT, no CLA.

## 16. Open questions, for a stress test to attack

- Which Go proxy library the guard is built on, and the exact fence semantics for path and method rules (transport allowlists are separate from the semantic policies bound in typed connectors).
- The worker protocol as Connect RPC and protobuf (shapes are fixed, the file is not written).
- The DBOS compatibility spike on SQLite (verified upstream: v1.8.0 ships a pure-Go SQLite driver) and Postgres: crash recovery, timers, concurrency.
- Which frameworks wrap mode supports first.
- Transaction tokens and SPIFFE for identity per hop; the signed A2A card.
- How a person re-confirms identity for high-risk approvals in a chat channel.
- Files and voice, multi-tenancy, browser and computer use, payments (missing pieces, all after launch). Memory and knowledge moved before launch on 10 November 2026 (section 18) and were designed on 12 November 2026 (section 19).
- The platform name; the marketing plan before launch; the revenue share and source-code policy for the marketplace.
- Undo for writes and own containers per step: v1 or later.

## 17. Revisions after outside validation (v1.1)

Two rounds of outside review (recorded in the project as "Validation of the outside research" and "Validation round 2") changed the following, none of it visible in the flow or the classes a developer writes: writes as operations with runtime-minted ids, a write outcome algebra with `unknown` and parked runs, `unique` as a business rule replacing an input-derived idempotency key (which would have put personal data into provider keys), approvals bound to the write's full input with execute-time refusal and policy rerun on change, per-slot approval answers, whole-call budget reservation, build-time mapping evaluation in a separate process with a purity rule and a visible "reads may be incomplete" marker, a staged fakes-mode boundary, the CA certificate in the worker and keys only in the guard, driver discovery without executing packages and `--ignore-scripts` for driver installs, "operational risk" as the name of the manifest's risk level, "evidence for your controls" and never "compliant" in public wording, and claims tied to the test gates that prove them. The developer promise for the homepage is "Build agents your team can understand and control"; the buyer line stays "proof, in your own cloud". The differentiation claim is the complete experience, not a list of features: durable approvals and input-bound approvals also exist in the AI SDK's workflow path; editable approvals bound to the action, a flow a non-coder reads, play with no key, the guard outside the code and evidence by design are the combination to prove, measured against both AI SDK paths with versions, setup effort and operating burden recorded. Adoption is measured by external teams using a non-demo workflow in three of the last four weeks, not by stars.

## 18. Launch scope (v1.2)

On 10 November 2026 the owner ruled that ten items ship before the public launch. `docs/launch-scope.md` says what each means, what exists today and when it is done. In short:

1. A first set of connectors: any MCP server works as a connection, a generic HTTP connector reads an API description, and six to eight connectors of our own each ship with a fake.
2. More than one model provider. Done on 10 November 2026: Anthropic, OpenAI and a local model.
3. Three example agents to copy: refund, support triage, lead follow-up.
4. The interface for memory and knowledge, before any driver.
5. A five-minute guide to send traces to Langfuse or Grafana.
6. Memory and knowledge: remembering a customer, and search over the owner's own documents.
7. About thirty connectors, and a way for the community to publish their own.
8. Finding a bad run: run search, cost per run, and eval results in the receipt.
9. Approvals in Slack and Teams, as section 7.7 describes them.
10. Sign-in for tools per end user.

This changes section 16: memory and knowledge are no longer "after launch". It adds to the build order of section 14 and does not change a fixed decision of section 15.

The remaining build before release is defined in `docs/design/remaining-build.md` (17 November 2026), summarised in `docs/launch-scope.md`. It is the build instruction for Baori from that date. It replaces "Baori design: runs, waiting, big work, storage and deployment (17 Nov 2026)" and the Baori parts of "Memory and knowledge: what is built, how it runs with Egret, what is left (17 Nov 2026)". Most of phases A to E and H is built since; `docs/progress.md` says, item by item, what is built and what is left.

## 19. Memory and knowledge: the contracts (v1.3)

On 11 and 12 November 2026 the owner ruled the two contracts of launch item L4, the picks that were open in L1 and L2, and the acceptance demos of L6. `docs/design/memory-and-knowledge.md` is the specification; `docs/design/decisions-47-51.md` is the summary. It was built from 13 November 2026 (launch items L4 and L6 in `docs/launch-scope.md`). In short:

1. **Memory** is a typed record per subject, looked up exactly, with no model call and a hard cap of 2 KB. A flow reads it with `.recall(CustomerNotes).about(...)` and writes it with `.remember(CustomerNotes).with(...)`. Memory is reached through flow lines only. All rules live in the guard; a driver is simple storage on a wire contract.
2. **Knowledge** is one set fed by many sources, searched with `.search(Policies).for(...)`. A folder in the app needs no configuration, and connections are sources too. Search works by words with no key, and by meaning as well when an embedding model is configured. One search returns at most 2 KB of whole passages, each with its source and data class.
3. **Everything that comes out of knowledge is untrusted,** and so is free text in a run's input. Only trusted values may name the subject of a memory.
4. **People's data:** a memory with personal fields is kept one year after the last write by default; one command shows everything about a subject and one erases it, run history and knowledge included.
5. **Connectors and models:** Zendesk then Intercom; HubSpot, then GoHighLevel, then Perspective as a lead source; one driver for hosted services in the OpenAI format, with Mistral first.
6. **The L6 demos** are told as one week in a small online shoe shop, with checks behind each story that code can verify.

What this changes in this document:

- **Section 5:** the manifest's `memory` and `knowledge` lines become lists of grants in the shape connections already use (`customer-notes:read`, `policies:read`). The schema change belongs to the build run.
- **Section 16:** multi-tenancy stays after launch, but the tenant is already in every memory and knowledge key, one fixed value per installation. The store spike listed there is what the L6 drivers wait for.
- **Section 14:** two build runs are added, the contracts and then the drivers. The drivers need the durable store first.

It does not change a fixed decision of section 15. The learning loop that was shaped in the same session (`docs/design/learning-loop.md`) is a concept and is not part of the launch scope.

## 20. AI First: Phase I (v1.4)

On 25 November 2026 the owner added the AI First work to the remaining build as Phase I. `docs/design/ai-first.md` is the specification, with every item's goal, reason and check; `docs/progress.md` tracks it with every other phase. In short:

1. **A person talks to their coding agent and the agent does the work.** Session one goes from an empty folder to a local peak, a built agent proven on the person's own case, with no call to any Eliyce server.
2. **Contracts first.** Every schema in `@baori/contract` is versioned; the new ones (release bundle, trust policy, source upload, state, case, session receipt, common) are written before the code; one signing family (DSSE, with RSA-2048 and keyless Sigstore); the connector protocol moves to DSSE with the first `contract-v1` tag.
3. **Session one:** `baori create` (with `npm create baori` as a thin shim) makes the project and a draft agent by code, with Paqad's files pre-made and the sandbox on; the case is scrubbed on the laptop, kept out of git by the ignore file and by a refusal at build, and frozen as a test (a git hook comes after launch, TD-01MB4TNFJGFVV9BS8T2K483M65); the living view draws drafts in their own style; the Baori local MCP and the Baori plugin (built per host from one source) let the coding agent do all of it; one band per project; a session receipt at the local peak.
4. **Going live:** `baori release` writes a signed release bundle and posts nothing; the customer's server trusts only keys in its own signed trust policy, takes the source straight from the laptop, builds it in a sandbox, and runs only what the policy allows; test environments hold messages to anyone outside their reach. Two things come after launch: a page on the person's own computer to paste a key or type people into (TD-01MB4TNECZX1QF0V3TCGMFCA3H), and a wider policy that cannot be confirmed before the change was opened (TD-01MB4TNGQH7JYA6AYFK2CW6XRE).

What this changes in this document:

- **Section 6:** the installer `npm create baori` becomes a thin shim over `baori create`, which holds the logic.
- **Section 8:** "dashed boxes for draft" becomes a draft style of its own plus the word "draft"; dashes keep their run-state meanings.
- **Section 9:** the guided ship command becomes `baori release`, which writes the signed release bundle and posts nothing; Egret's client hands it to Egret. `baori ship` stays one minor version as an alias. The docs-search MCP of this section is the Baori local MCP, answering from a docs bundle shipped with the install.
- **Section 11:** which keys a customer's server trusts is decided by a trust policy the customer signs, never by the platform.

It does not change a fixed decision of section 15.
