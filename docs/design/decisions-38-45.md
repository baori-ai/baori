# Build session decisions 38 to 45 (2 November 2026)

These continue the numbering of the decisions log kept in the design project. The design they settle is `docs/design/first-slice-v3.md`.

## 38. The name is Baori

The framework is called **Baori**, at baori.ai. "Forge" stays the working name for the platform until that name is chosen.

- npm: the bare package `baori` is the core; the rest under `@baori/*` (decision 40).
- CLI: `baori` (`baori make:agent`, `baori dev`); installer `npm create baori`.
- GitHub: org `baori-ai`; `baori-ai/baori` is the core monorepo, `baori-ai/baori-app` the starter kit. Go module `github.com/baori-ai/baori/runtime`.
- Config: `.baori/` folder, `BAORI_` env prefix. Files a user writes stay brand-neutral: `agent.yaml`, `agents/`, `steps/`, `tools/`.
- Schema ids: `https://baori.ai/schema/agent.json`, `plan.json`, `events.json`.

## 39. The five decisions before the first line

1. **Repository shape: one monorepo for the core**, split read-only per package later, the way `laravel/framework` publishes `illuminate/*`. Every driver, channel and connector is its own package; community packages have their own repositories; first-party drivers may live in the core monorepo with read-only splits. The contract package has zero dependencies and is published on its own.
2. **Versions:** Node 22 as the floor, tested on 22, 24 and 26; ESM and CommonJS both shipped; the SDK depends on Standard Schema only, Zod is the documented default and an optional peer; Go 1.27 with the go directive at 1.26; SQLite locally, Postgres 18 in production; TypeScript 5.x.
3. **DBOS:** the plan executor is a pure interpreter of plan JSON behind a store interface; in-memory first. DBOS Go v1.8.0 ships a pure-Go SQLite driver, so the store is DBOS on SQLite locally and Postgres in production, one store, after a compatibility spike that follows the first milestone.
4. **Licence: MIT**; DCO sign-off instead of a CLA; the free parts never move to a source-available licence.
5. **Scope:** settled by decision 38.
6. **The build runs on Paqad from the first commit**, with the contract package as the first thing Paqad is pointed at.

One addition to the first slice: a test proves that a hand-written plan and the plan compiled from the SDK are identical, so the living view can never draw what the agent will not do.

## 40. Package naming, driver registration and the Laravel-style keys

npm, Composer and PyPI all forbid a second level (`@baori/notification/slack` cannot be a package name), so the Prisma pattern is adopted.

1. **Modules (families) live in the core as import paths:** `baori/store`, `baori/models`, `baori/notifications`, `baori/broadcasting`, `baori/logging`, `baori/tools`, `baori/testing`. Each holds the small contract every driver of that family implements.
2. **Every driver is its own package, named module first, hyphen, driver:** `@baori/notification-slack`, `@baori/store-postgres`, `@baori/model-anthropic`, `@baori/connector-jira`. Module names are written in full. Surfaces keep plain names: `@baori/contract`, `@baori/view`, `@baori/console`, `@baori/auth`.
3. **Drivers are never imported.** A driver package declares itself in its `package.json` (`"baori": { "notification": "slack" }`); the core discovers installed packages at startup by reading that metadata, never by executing a package, and activates them from a pinned list.
4. **Code and `agent.yaml` name a driver by its short id only.** Ids are unique within a family.
5. **Only building blocks are imported:** the base classes, the testing helpers, and a driver's own extras.
6. **Community packages mirror the pattern in their own scope:** `@acme/baori-notification-telegram`.
7. **Tool names from a connector package carry one prefix in `agent.yaml`:** `jira/search`; a project's own tools stay short.
8. **Driver ids are keys, the Laravel way, never `channel:target` strings.** `notifications.refund-issued: { slack: '#support', email: finance@acme.com }`. An unknown key fails validation with "no notification driver named teams is installed".
9. **In code, channels are fluent chains or `via` maps**, and a driver adds its method without being imported (declaration merging; `baori dev` writes `.baori/drivers.d.ts`).
10. **Sequence is always the chain.** A step never contains a sequence of its own. Approvals one after the other are two approval steps; several at once with the first N winning is one step with `count`; escalation is inside the step. `owner` is identity, never waited for.

## 41. Steps are classes; the agent is the flow; defaults come from the environment

1. **Every building block is a class that extends a base class:** `Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Agent`, and `Event`. Settings are properties, the work is a method (`run`, `show`, `toSlack`, `flow`). Callbacks stay allowed where they read better (a mapping, a condition), never as a replacement for a class that does work.
2. **Lean and mean: define only what you override.** Every base class carries the framework's defaults for its kind of step, set by the environment: the framework first, then the project's config, then `agent.yaml`, then the class, then the flow line. A class that needs nothing special is three lines.
3. **The agent class holds the flow and nothing else:** `flow()` returns the chain. Each line is one step; a modifier applies to the step on the line before it. Inside `parallel`, entries are built with `step(...)`.
4. **The flow vocabulary:** running order (chain, `parallel`, `.optional()`; `group`, `race`, `each` after the slice); deciding (`stopUnless`, `.when(cond)`; `branch`, `repeat` later); people and time (`approval` with `.when` and `within`, `count`, escalation inside the step; `after`; `wait`; `waitFor(Event, match)`); the `or...` family when something does not resolve, `orStop` the default; failing (`tries`, `timeout`, `orUse`, `failed()` on the class, `onFailed` on the agent, budget stops); agent-level `unique`, sub-agents as steps. Not added, on purpose: arbitrary graphs with edges, and steps that wait on other steps by name inside a parallel group.
5. **In the slice:** the base classes, `step()`, `optional`, `when`, `after`, `wait` and `waitFor` with `within` and the `or...` family in the plan schema and on the view from day one.
6. **Unchanged:** `agent.yaml`, the plan, fakes keyed by class, the make commands.
7. **Defaults never make something more permissive.** A tool with no `access` is `read`. A write must always be written down (`access = 'write'`), and the compiler refuses a tool used in a write position without it. Hosts, data classes, risk and budgets default to the narrower choice.

## 42. The stress-test changes to the first-slice design

1. Worker protocol: `/map`, `/execute`, `/condition`, `/output`, `/fake`. AI steps belong to Go: the worker maps the input, Go calls the model (or the fake registry) and validates the output.
2. An approval shows values and returns them, changed or not (`show(c)`, `canChange`); a skipped approval returns the original values. The next step reads `c.largeRefund.amount`, never a fallback.
3. Secrets per tool with hosts; the manifest's top-level `secrets` is a map `SHOP_TOKEN: { hosts: [...] }` (the plain list stays valid).
4. `untrusted` is a common step field; the runtime propagates it through the context by reads.
5. The worker records reads at run time too and returns them in `/map`.
6. Tool names allow one package prefix (`jira/search`).
7. `condition: { reads }` replaces `when: true` on gates and approvals.
8. Failure actions: `handOver`, `stop`, `alert`.
9. The `baori` package ships the Go runtime binary per platform; the dev command loads TypeScript through Node's own type stripping, with `tsx` only as a fallback.
10. `threadId` is required on `RUN_STARTED`; the runtime generates one when the caller gives none.

## 43. Conventions over configuration: the flow reads like a sentence

The framework guesses the obvious, checks the guess at build time (code, zero tokens), and asks only when the guess is not safe.

1. **A step names its own key.** `key = 'facts'` (default: the camelCase class name); the flow reads `c.facts`. `.as('...')` for a one-off rename. `.approval('support-lead')` gives `c.supportLead`.
2. **Inputs are wired by name, checked at build time.** No mapping when the input matches an earlier output or every field exists by name in the context. When the guess is not safe, the build stops with a sentence: "ProposeCompensation needs risk: name the field after the step, or give it with .with((c) => ...)". A wire is never guessed silently wrong.
3. **The output is wired the same way;** `.output((c) => ...)` only for renames.
4. **Simple approvals and notifications need no class.** `.approval('support-lead')`; `.notify('#support')`; `.notify('legal@acme.example', 'High-risk complaint')` picks the driver from the target's shape. A class only for `show`, `canChange`, several approvers, several channels or rich messages.
5. **Settings are verbs on the flow line:** `.tries(2)`, `.optional()`, `.when(...)`, `.within...`, `.after...`; the object form stays for the rare full override.
6. **Time reads like Carbon.** `within`: `.withinMinutes(30)`, `.withinHours(2)`, `.withinDays(2)`, `.withinWeeks(1)`, `.withinAMinute()`, `.withinAnHour()`, `.withinADay()`, `.withinAWeek()`, generic `.within(2, 'days')`. `after`: `.afterMinutes(5)`, `.afterAnHour()`. `wait`: `.waitMinutes(30)`, `.waitAnHour()`, `.waitDays(1)`, `.waitUntil(date)`. Inside approvals: `.remindAfterHours(4)`, `.escalateAfterADay()`. Duration strings are not part of the flow API; the short strings stay in `agent.yaml`.
7. **Connections are project-level.** A tool never names its service; `service` in a class is the exception. Retry safety of writes is the runtime's (operation ids); `unique` is an optional business rule.
8. **A gate's id comes from what it reads.** `.stopUnless((c) => c.type === 'refund')` is labelled "unless type is refund" and gets the key `unlessType`.
9. **An AI step's output is unwrapped when it has one field.** The compiler prints a note when such an output grows past one field.
10. **`orStop()` is the default**; `.orHandOver` and `.orContinue` are written only when they differ.
11. **Where it stops:** mappings are functions, never strings; `access = 'write'` stays mandatory; `.when(...)`, `.tries(n)` and `.optional()` stay explicit; `.parallel` keeps its name.
12. **After a step has failed: nothing written means stop; continuing is written in one word.** The concept is `.orUse(...)`: when the step fails, run something else and put its output under the failed step's key. `.orUse` takes another step class, a built-in step parameterised (`HandOver.to('finance')`), a small function, or a sub-agent. Sugar: `.optional()` and `.orContinue()` are `.orUse(nothing)`; `.orHandOver('finance')` is `.orUse(HandOver.to('finance'))`; `.orStop(reason)` is the default; `.orRetryLater()` parks the run. A fallback write runs only after a `failed` outcome, never after `unknown`.
13. **`failed()` on the class, the Laravel way.** Precedence when a step fails: the flow line's `or...` first, then the class's `failed()`, then the agent's `onFailed()`, then stop. On stop, the run page shows the failed step in red with the reason, and after a fix the run resumes from that step.

### The naming grammar

A flow should read like a sentence or a paragraph, and a class name should read like the words you would say. Baori preaches this through the docs, the stubs and a lint warning; it never blocks on it. No prefixes or suffixes: the base class already says what a thing is.

| Kind                     | Grammar                                          | Examples                                                                                                             | Not this                                                    |
| ------------------------ | ------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------- |
| Tool, AI step, code step | verb + object, imperative                        | `LookupOrder`, `ClassifyTicket`, `AssessRisk`, `IssueRefund`                                                         | `OrderLookup`, `Classifier`, `RiskService`, `RefundHandler` |
| Agent                    | the matter it handles, a noun                    | `Refund`, `Complaint`, `OrderStatus`; a sub-agent that does one job keeps the verb form, `GatherFacts`, `FraudCheck` | `RefundAgent`, `HandleRefund`                               |
| Approval                 | the decision being asked                         | `LargeRefund`, `FourEyes`, `HighRiskCompensation`                                                                    | `ApproveRefund`, `RefundApproval`                           |
| Notification             | what happened, past tense                        | `RefundIssued`, `ComplaintResolved`                                                                                  | `NotifyTeam`, `RefundNotification`                          |
| Event (waited for)       | what happened outside, past tense                | `CustomerReplied`, `PaymentConfirmed`                                                                                | `OnCustomerReply`, `PaymentEvent`                           |
| Fallback (`orUse`)       | the replacement, named like the step it replaces | `TemplateReply`, `HandOver.to('finance')`, `ManualRefund`                                                            | `RefundFallback`, `OnFailure`                               |
| Key (`c.<key>`)          | the result, a noun                               | `order`, `customer`, `facts`, `risk`                                                                                 | `lookupOrderResult`, `data`, `res`                          |
| `agent.yaml` names       | the class name in kebab-case                     | `lookup-order`, `refund-issued`                                                                                      |                                                             |

How it is preached: the `make:*` stubs put the grammar in the generated file; the commands suggest a better name when the one given has a suffix; a lint rule warns; the living view shows the class names, so a flow that reads badly is seen badly.

The two agents in the final form:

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

```ts
export default class Complaint extends Agent {
  input = ComplaintTicket
  output = ComplaintResult

  flow() {
    return this.step(GatherFacts)
      .parallel('assess', [step(AssessRisk), step(CheckPolicy), step(PastComplaints).optional()])
      .step(ProposeCompensation)
      .step(TranslateOffer)
      .when((c) => c.facts.language !== 'en')
      .approval('support-lead')
      .when((c) => c.risk.level !== 'low')
      .withinADay()
      .orHandOver('support-manager')
      .approval('finance')
      .when((c) => c.supportLead.amount > 500)
      .withinDays(2)
      .waitMinutes(30)
      .step(IssueCompensation)
      .tries(2)
      .step(SendReply)
      .waitFor(CustomerReplied)
      .withinDays(3)
      .orContinue()
      .notify(ComplaintResolved)
      .notify('legal@acme.example', 'High-risk complaint')
      .when((c) => c.risk.level === 'high')
      .onFailed()
      .alert('#support-ai')
  }
}
```

A tool that needs nothing special:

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

A tool that owns its own recovery:

```ts
export class IssueRefund extends Tool {
  access = 'write'
  unique = ['orderId']
  input = z.object({ orderId: z.string(), amount: z.number() })
  output = z.object({ ok: z.boolean(), amount: z.number(), reference: z.string() })

  run({ orderId, amount }: In<this>) {
    return payments.refund(orderId, amount)
  }
  reconcile(op: Operation) {
    return payments.find(op.id)
  }
  failed(error: Error, c: Ctx) {
    return payments.queueManualRefund(c.order.id, error)
  }
}
```

## 44. The first-slice design is final

The four open questions, settled:

1. Explain mode on the living view and `baori explain <agent>` (the flow as a paragraph, generated from the plan) are in the slice.
2. Conditions take an optional human label first (`.when('risk is not low', (c) => ...)`); without one, the label is derived from the reads.
3. The project config file is `baori.config.ts`.
4. Sample inputs are generated from the input schema by default; `agents/<name>/samples.json` overrides them.

## 45. The outside validation rounds

Two rounds of review by another agent, checked fact by fact (DBOS steps are at least once; DBOS Go v1.8.0 ships a pure-Go SQLite driver; the AI SDK has durable approvals and signed input binding but no editing of approved values; Stripe prunes idempotency keys after 24 hours and forbids personal data in them; Node's `vm` is not a security mechanism; npm lifecycle scripts run on install). Adopted, none of it visible in the flow or the classes a developer writes:

1. **Writes are operations.** Before dispatch the runtime mints an operation id and persists it (write-ahead) with tenant, provider account, tool, release digest and a canonical argument digest. Outcomes `pending`, `sent`, `done`, `failed`, `unknown`. An `unknown` write is never continued past, retried freely or replaced by a fallback; it is resolved by a same-id retry only where the connector declares an idempotency contract within retention, else by the tool's optional `reconcile(op)`, else by parking the run for a person. `unique = ['orderId']` is a separate business rule enforced by the store; it replaces the input-derived idempotency key.
2. **An approval binds the whole action.** Full-input digest, operation id, tool, release digest, tenant, requester, expiry and policy version; at execute time the write is refused unless the digest matches, allowing differences only in `canChange` fields and only to the approved values; a changed value reruns the approval conditions. Answers are per approver slot, distinct identities, atomic, single-use tokens.
3. **Budgets reserve the whole bounded call** atomically before dispatch (after the slice).
4. **Mappings are evaluated at build time in a separate process** under Node's permission model with a time limit and a purity rule; steps whose reads may be incomplete carry `readsPartial`. Explicit dependency declarations by the developer are rejected. `.trusted()` is audited.
5. **Fakes mode is a boundary by stage:** in the slice, no keys, no connectors, only the shipped fakes reachable, scratch directory only, no child processes, the guard refusing every outbound request.
6. **The CA certificate may sit in the worker; private keys and credentials only in the guard.** Drivers are discovered from `package.json` metadata only, activated from a pinned list, installed with `--ignore-scripts` by default.
7. **Claims are tied to their gates.** The milestone claims play with no key and approve with a change. Safe recovery and race-free approvals open in step 7; no external effects in fakes mode in step 8; hard budgets in step 6.
8. **Words.** `risk` is operational risk; public wording is "evidence for your controls", never "compliant"; the developer promise is "Build agents your team can understand and control".
9. **The differentiation claim is the complete experience**: editable approvals bound to the action with the policy rerun, a flow a non-coder reads drawn and played by code, play with no key, the guard outside the code, evidence by design.
10. **Decisions adjusted:** 39.1 (first-party drivers may live in the core monorepo); 39.3 (DBOS on SQLite locally and Postgres in production, one store, after the spike); 43.7 (`unique` replaces the input-derived idempotency key).
