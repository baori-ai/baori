# Decisions during the build

Details the design leaves open, settled while building. Each entry is dated and has a status: accepted, superseded or rejected. An entry is superseded by a new one, never edited. The design is `docs/design/first-slice-v3.md`; the decisions it rests on are in `docs/design/decisions-38-45.md`.

## 2026-11-03: Step titles: a title property and a .title modifier (OC-1)

Status: accepted.

Every step class has a `title` property; its default is the sentence-cased class name (`FraudCheck` is "Fraud check"). Titles no class can give (gates, approvals, parallel groups, lines with `.tries` or `.orUse`) are written on the flow line with `.title('...')`. This is a new modifier, so it is recorded here (RL-1c9b). Rejected: composing titles from phrase tables, and reusing the label-first argument of decision 44.2 (it would change the derived gate labels the plan holds).

## 2026-11-03: An approval binds the next write after it (OC-2)

Status: accepted.

Each approval line binds the first write tool line after it in the flow, inside parallel groups too. The compile stops with `approval-without-write` when an approval has no write after it, and with `approval-after-write` when a write's `approval:` in agent.yaml names an approval that does not come before it.

## 2026-11-03: Mappings are evaluated in a separate process now (OC-3)

Status: accepted.

The compiler starts a child `node --permission` process with read access to the project folder, the framework package and the installed packages (each `node_modules` above the project and the folders its links point to), and no write, network, child-process, worker or addon permission. It has a time limit (10 seconds by default, `limitMs` in `compileAgent`) and an empty environment. Inside it, the clock, random numbers and the environment throw while a function runs. The child returns reads, field-to-path maps and the function source, never a tool body or `CodeStep.run`. The evaluator (`compile/evaluate/proxy.ts`, `purity.ts`, `evaluate.ts`, `slots.ts`, `child-main.ts`) is unit-tested in process; `child-entry.ts` is a two-line shell.

Two Node limits, found while building. V8 coverage is not written by a process started with `--permission`, even with write access to the coverage folder, so the shell's two lines are exercised by the integration tests in `packages/baori/test/evaluator-process.test.ts` but do not appear in the coverage report. Node has no way to drop read access after loading, so a mapping that reads a file inside the project folder is not refused; a read outside it is. A resolve hook lets the child load `.ts` files that import `./x.js`.

## 2026-11-03: Connections list their tools and hosts (OC-4)

Status: accepted.

`baori.config.ts` exports `config = defineConfig({ namespace, connections })`, a named export because only `agents/<name>/agent.ts` may default-export (RL-c244). Each connection lists its tools and hosts; a tool takes its `service` and `hosts` from the connection that lists it and never names its service (the `service` property is the exception). agent.yaml may narrow the hosts, never widen them. A listed tool with no class, and connection hosts that differ from the hosts of a secret its tools use, stop the compile.

## 2026-11-03: A code step reads what its .with mapping reads (OC-5)

Status: accepted.

A code step has no input schema in the plan; its `reads` are the reads of the `.with((c) => ...)` mapping on its line, or of the line it stands in for as a fallback.

## 2026-11-03: An agent has a key and a title as a step (OC-6)

Status: accepted.

`Agent` has `key` and `title` like the step classes, so `FraudCheck` as a step is key `fraud`, title "Check for fraud". The inline plan's own title stays the sentence-cased class name, "Fraud check".

## 2026-11-03: The context is typed from literal keys (OC-7)

Status: accepted.

A class declares its key as a readonly literal (`override readonly key = 'order'`), and each line adds that key with its output to the context type. One-field AI and code outputs are unwrapped, optional steps are `T | undefined`, and an approval's key holds the shown values. A key typed only as `string` adds nothing to the context.

## 2026-11-03: Ids that cannot be derived are set with .as (OC-8)

Status: accepted.

`.as('coolOff')` and `.as('tellTeam')` name the wait and the notify lines of the refund flow. A wait without `.as` is `wait`; two waits without `.as` stop the compile with `two-waits`.

## 2026-11-03: The refund flow adds only the lines the plan needs (Gap A)

Status: accepted.

The Acme Shop refund flow is the flow of design section 1.1 plus the fewest lines the hand-written plan needs. Each difference has its own entry below.

## 2026-11-03: Refund flow difference: .with on the order and customer lookups

Status: accepted.

`LookupOrder` and `LookupCustomer` take `{ id }`, and the ticket has its own `id`, so wiring by name would read `input.id`. The entries say `.with((c) => ({ id: c.input.orderId }))` and `.with((c) => ({ id: c.input.customerId }))`. The two entries sit in a `lookups` constant above the class, typed with the ticket context, because the flow method may not pass 40 lines (RL-786d).

## 2026-11-03: Refund flow difference: .with on the fraud-check line

Status: accepted.

`FraudCheck` takes `{ customerId, amount }` and no earlier key holds `amount`, so the line maps `customerId: c.customer?.id, amount: c.order.total`.

## 2026-11-03: Refund flow difference: .with on the refund and reply lines

Status: accepted.

At the refund line `amount` must come from `largeRefund.amount`, the approved value, and at the reply line both `refund` and `largeRefund` hold `amount`, so both lines map their input with `.with`. The reply line without its `.with` is the wrong-wiring test.

## 2026-11-03: Refund flow difference: .output for refunded, amount and reply

Status: accepted.

No key is named `refunded` and several hold `amount`, so the agent's output is `.output((c) => ({ refunded: c.refund.ok, amount: c.refund.amount, reply: c.reply }))`.

## 2026-11-03: Refund flow difference: .as('coolOff') and .as('tellTeam')

Status: accepted.

The plan names the wait `coolOff` and the notification `tellTeam`; neither can be derived (OC-8).

## 2026-11-03: Refund flow difference: .title sentences

Status: accepted.

The two gates, the parallel group, the two approvals, the refund line and the reply line carry `.title('...')` (OC-1). `LookupCustomer` carries the title "Look up the customer, if you can" as its class title rather than on its entry, which keeps the flow method within 40 lines.

## 2026-11-03: Refund flow difference: TypeScript the design text leaves out

Status: accepted.

Class members are written `override readonly` (`noImplicitOverride`, RL-4c46), and `flow()` declares its return type `AgentFlow` (the lint requires a return type on exported methods). Prettier lays the flow out one call per line.

## 2026-11-03: Fraud-check flow difference: .with on the verdict line

Status: accepted.

`ScoreRisk` is a code step, so its reads come from `.with((c) => ({ count: c.history.count, total: c.history.total, amount: c.input.amount }))` (OC-5).

## 2026-11-03: The first build error stops the compile (Gap B)

Status: accepted.

A compile reports one `BuildError`, the first it meets, and returns no plan.

## 2026-11-03: The design document is brought in line now (Gap C)

Status: accepted.

`docs/design/first-slice-v3.md` sections 1.1, 3.2 and 3.3 show the demo flow as built and state the choices above.

## 2026-11-03: The ./testing export waits for the helpers (Gap D)

Status: accepted.

`packages/baori/package.json` exports only `.` until `baori/testing` is built.

## 2026-11-03: Schemas convert through Standard JSON Schema

Status: accepted.

The compiler calls `~standard.jsonSchema.output({ target: 'draft-2020-12' })` and drops `$schema`; `dataClass` from `.meta()` passes through. A schema without the interface, or a construct the converter refuses, stops the compile. No runtime dependency is added: the alternative considered, importing `z.toJSONSchema`, would make zod a runtime dependency of `baori` (RL-91fc).

## 2026-11-03: Simplest readings of open details

Status: accepted.

- A condition's label is read from its source in the child process: `c.path`, an operator and a literal (`when order total is over 100`), or a bare `c.path` (`unless fraud ok`); anything else falls back to its reads. A gate's default title is "Stop unless" and those words; its default `otherwise` is stop.
- `unique: [orderId]` resolves through the line's field-to-path map, so it is `order.id`.
- The plan title of an agent is its sentence-cased class name; the namespace comes from `baori.config.ts`.
- `onFailed().alert(target)` picks Slack for `#channel` and email for an address.
- When two earlier keys hold a field, the sentence names them nearest first.
- An AI step with no model on the class or in agent.yaml uses the tier `default`.
- `APPENDIX.md` is stale; `packages/contract/examples/refund/plan.json` wins. That file ends without a newline, so the byte test compares it with `JSON.stringify(plan, null, 2)` and adds nothing.

## 2026-11-03: Deferred from this change

Status: accepted.

Not built here, as the slice brief says: `waitFor`, `.untrusted`, `.trusted()`, `.budget`, `.orRetryLater`, `readsPartial` detection and its adversarial suite, the declared-but-unused warnings, driver discovery, the CLI, the worker, `baori/testing` fakes and the compile benchmark.

## 2026-11-03: Node 25 is the floor (amends decision 39.2)

Status: accepted.

Decision 39.2 set Node 22 as the floor. The compiler's evaluator needs Node 25: the stable `--permission` flag with network refusal, `module.registerHooks`, and type stripping without a flag. `engines.node` is `>=25` in the root and in every workspace, so they stay equal (RL-c21b). Network refusal from a mapping is now guaranteed by the permission model, not only by the absence of a driver.

## 2026-11-03: Child coverage is collected through the inspector (supersedes the coverage note of OC-3)

Status: accepted.

When a test run collects coverage (`NODE_V8_COVERAGE` is set, read in `src/config.ts`), the child is started with `--allow-inspector` and `--import compile/evaluate/coverage-hook.ts`, which takes V8 precise coverage of `child-entry.ts` and `resolve-hook.ts` and prints it on stderr; the compiler writes it into the runner's folder (`src/project/coverage.ts`). The child's own `NODE_V8_COVERAGE` is set empty, so the modules it shares with the test process are not reported twice with different positions. Outside a coverage run the child never gets the inspector. Node warns that `--allow-inspector` can weaken the permission model; it is used only in coverage runs. The coverage hook itself starts the profiler, so it is not reported.

## 2026-11-03: Mappings may not read the filesystem, inside the project or out (supersedes the read note of OC-3)

Status: accepted.

While a mapping, condition, show or message runs, every read function of `node:fs` and `node:fs/promises` throws, so a mapping that reads a project file such as `.env` stops the compile with `impure-mapping` ("reads the filesystem") and nothing it read can reach a sentence. Writes, sockets and processes are still refused by Node's permission model. The clock now also covers `Date()` called as a function, `process.hrtime`, `process.hrtime.bigint` and `process.uptime`; random numbers cover `crypto.getRandomValues`.

## 2026-11-03: Risk and data classes take the narrower value

Status: accepted.

A tool's risk is the higher of the class's and agent.yaml's (a class saying low and agent.yaml saying high gives high). A notification's data classes are the overlap of the class's and agent.yaml's; no overlap stops the compile with `no-data-class`.

## 2026-11-03: A class service must match its connection

Status: accepted.

`Tool.service` may restate its connection's name but not name another; a different name stops the compile with `service-mismatch`.

## 2026-11-03: A sub-agent is checked against the parent's narrowed hosts

Status: accepted.

The hosts a sub-agent may reach are the parent's tool hosts after agent.yaml narrowed them, not the whole connections.

## 2026-11-03: baori declares no side effects

Status: accepted.

`packages/baori/package.json` sets `"sideEffects": false`; importing any module of the package does no work.

## 2026-11-03: The root build skips Acme Shop

Status: accepted.

`npm run build` builds `@baori/contract` and then `baori`. Acme Shop emits nothing; `npm run typecheck` (`tsc -b`) and its own tests cover it.

## 2026-11-03: The contract package's engines line moves with the floor (amends INV-12)

Status: accepted.

INV-12 keeps `packages/contract` unchanged in this change, with one exception the developer allowed: the `engines.node` line of `packages/contract/package.json` is `>=25`, so every workspace states the same floor as the root (RL-c21b). Nothing else in the contract package changes.

## 2026-11-03: --allow-inspector in coverage runs only, a known weakening

Status: accepted.

The child evaluator gets `--allow-inspector` only when `NODE_V8_COVERAGE` is set, which happens inside test coverage runs. Node warns that the flag can weaken the permission model; this weakening is accepted for coverage runs only. A normal compile never passes the flag.
