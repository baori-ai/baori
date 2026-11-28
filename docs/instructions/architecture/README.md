# Architecture

What exists today and how the pieces are meant to fit. The full design is `docs/requirements.md` (section 7); this page is the map of the repository against it. Where something is planned and not built, it says so.

## The picture

```
 developer writes                    build (code, zero tokens)            runs and draws
 ----------------                    -------------------------            --------------
 app/**/*.ts, with agents <Name>.ts  ->  baori compiler  ->  plan.json  ->  runtime (the guard, Go)
 app/**/agents/<name>/agent.yaml     ->  checked against agent.json        |  calls the worker for
                                                                           |  mappings and tool bodies
                                                                           v
                                                         events (AG-UI)  ->  living view (@baori/view)
```

Everything meets at the contract. The compiler produces a plan that validates against `plan.json`, the manifest validates against `agent.json`, and every runtime event validates against `events.json`. The view draws only from the plan and the events, so it can never show what the agent will not do.

## The layers

| Layer                     | Where                   | Language                         | State                                                       |
| ------------------------- | ----------------------- | -------------------------------- | ----------------------------------------------------------- |
| The contract              | `packages/contract`     | JSON Schema 2020-12, TypeScript  | Built                                                       |
| The SDK and CLI (`baori`) | `packages/baori`        | TypeScript                       | SDK and compiler built; CLI planned                         |
| The worker                | inside `packages/baori` | TypeScript                       | Planned                                                     |
| The runtime, the guard    | `runtime/`              | Go                               | Built against a stub worker: `guard serve`, `guard version` |
| The living view           | `packages/view`         | TypeScript, bundled with esbuild | Planned (manifest only)                                     |
| The demo, Acme Shop       | `examples/acme-shop`    | TypeScript                       | Source: the refund and fraud-check agents, tests            |

## The contract (built)

`packages/contract` has no Baori dependencies on purpose: any package that plugs into Baori depends on it and nothing else.

- `schema/plan.json`: the compiled plan of one agent. Twelve step kinds (`tool`, `ai`, `code`, `gate`, `approval`, `notify`, `wait`, `waitFor`, `agent`, `parallel`, `sequence`, `each`) share a `common` block (id, title, reads, condition, optional, retry, timeout, risk, untrusted, budget, `orUse` fallback).
- `schema/agent.json`: `agent.yaml`. Required: `name`, `version`, `job`, `risk`.
- `schema/events.json`: one event per line, AG-UI types plus Baori `CUSTOM` events with dotted names. Every event carries `runId`, `seq` and a W3C trace context.
- `src/types.ts`: generated from the schemas by `scripts/generate-types.ts`. Never edited by hand (rule RL-097f).
- `src/index.ts`: the public API. `checkPlan`, `checkManifest`, `checkEvent` return `{ ok: true, value }` or `{ ok: false, problems }`; `explain` turns problems into one readable message; `walkPlan` visits every step with its dotted path, including parallel children, sub-agents and fallbacks. Also exported: `schemas`, `schemaIds`, `dataClasses`, `riskLevels`, `eventTypes`, `customEventNames`.
- `examples/refund/`: the hand-written refund agent as `agent.yaml`, `plan.json` and `events.jsonl`. The plan is the target the compiler must produce for the refund classes (rule RL-5511).

Validation uses Ajv in 2020-12 mode with `allErrors`. `dataClass` is registered as Baori's own schema keyword so field data classes survive validation; the guard and the view read it.

## The runtime (built against a stub worker)

`runtime/` is the Go module `github.com/baori-ai/baori/runtime`.

- `cmd/guard`: the guard command, `guard serve`, `guard store` and `guard version`. It wires the packages below together.
- `internal/plan`: decodes a compiled plan. `internal/schema`: a small JSON Schema checker for run inputs and event payloads, `Compile` stays fail-closed. `internal/schema/schematest`: the test-only check of an event stream, which strips the closed root of `events.json` and checks an event's keys by type. `internal/bind`: the canonical digest and the check of a write against its approval.
- `internal/engine`: interprets the plan, with an executor per step kind. It imports neither `net/http`, the worker client, the server nor a concrete store, and a test holds it to that. Its pure code sits in `internal/engine/scope` and `internal/engine/check`, under the same test. The folder is at its limit of 12 source files.
- `internal/store`: the store interface and its records. `internal/store/embedded` (SQLite at `storage/baori.db`, the default) and `internal/store/postgres` (over pgx, chosen in `config/store.ts`) share `internal/store/sqlstore` and pass `internal/store/conformance`, so a run outlives the process. `internal/store/memory` keeps everything in the process, for Go tests and `--store memory`. See [the store](../store/README.md).
- `internal/worker`: the HTTP client of the worker. `internal/worker/wire`: the protocol's messages. `internal/worker/workertest`: the stub worker, usable directly or over HTTP.
- `internal/events`: the event shape and the hub that wakes stream readers. `internal/server`: the HTTP API and the SSE stream.
- `internal/wakes`: the wake scheduler seam and the handling of one wake delivered from outside. `internal/wakes/eventbridge`: the Amazon EventBridge Scheduler driver, signed by `internal/sigv4`. `internal/wakes/wakestest`: a recorder for tests.

The real TypeScript worker is not connected yet: the guard calls `/health`, `/map`, `/execute`, `/condition`, `/output`, `/fake` and `/reconcile` over local HTTP, plus `POST /context` and `POST /context/drop` to hold a run's loop context once by SHA-256 digest (the step calls then carry `held: {run, digest}`, and a 409 `{"contextUnknown": true}` makes the guard send it again), and in the tests the stub answers. The guard never evaluates user code; the worker never holds a key. The behaviour and API are in `docs/modules/guard/`.

## Driver seams

The interfaces with a reason to exist under RL-f3a4:

| Seam                                                                                                                              | Declared in                | Implementations                                    |
| --------------------------------------------------------------------------------------------------------------------------------- | -------------------------- | -------------------------------------------------- |
| `Store`, where a durable store plugs in                                                                                           | `internal/store`           | `store/embedded`, `store/postgres`, `store/memory` |
| `Worker`, everything the engine asks of the agent's own code                                                                      | `internal/engine`          | `worker.Client`, `workertest.Stub`                 |
| `Clock`, reading and spending time                                                                                                | `internal/engine`          | the system clock, test clocks                      |
| `IDs`, random ids                                                                                                                 | `internal/engine`          | crypto random, test ids                            |
| `engine.Channels`, approval cards in the channels an approval's via names, told under the run's lock                              | `internal/engine`          | `channels.Service`                                 |
| `channels.Driver`, one approval channel: post, update, thread replies, the change modal and reading a verified press              | `internal/channels`        | `slack.Client`, `slack.Fake`                       |
| `signing.Verify`, the signing scheme a webhook or channel driver names, chosen by the scheme name as data, standard library only  | `internal/signing`         | `stripe`, `slack`, `hmac-sha256`, `hubspot-v3`     |
| `wakes.Scheduler`, arming a wake from outside the process: `Once`, `Repeat`, `Cancel`, used under `--wakes eventbridge`           | `internal/wakes`           | `eventbridge.Client`, `wakestest.Recorder`         |
| `secrets.Source`, a place a secret is read from by name, behind the 5-minute cache of `secrets.Reader`                            | `internal/secrets`         | `secrets.Dir`, `secrets.Env`                       |
| `frontdesk.Desk`, short-lived items that must not wake the run database: `Put`, `Get`, `Delete`, `Increment`, every item expiring | `internal/store/frontdesk` | `desktable.Table` (version 11), `frontdesk.Inside` |

## The first slice, in build order

From requirements section 14. Each step is done when its tests pass.

1. The contract. **Done**: three schemas, one refund example each, 17 tests.
2. The SDK: base classes, the flow builder, the recording proxy, driver discovery, the compiler. Done when the refund classes compile to `examples/refund/plan.json`. **Built**, apart from driver discovery.
3. The worker and the fakes registry.
4. The Go runtime against a stub worker. **Built**: `guard serve`, the engine, the embedded, Postgres and memory stores, the HTTP API and SSE, tested with `go test`.
5. The living view with explain mode.
6. `baori dev`, `baori build`, `baori explain`.
7. The Acme Shop example with the refund and fraud-check agents. **Started**: the agents and their tests.

Milestone: `npm run dev` in the example, play the "140 EUR refund" sample, approve with 120, the run finishes with 120, first step starting within 60 seconds.

## Boundaries that are fixed

- The framework never calls a model; model calls belong to the guard's adapters (RL-8808).
- The runtime is Go standard library plus `modernc.org/sqlite` for the embedded store, `github.com/jackc/pgx/v5` for Postgres, `github.com/go-sql-driver/mysql` v1.10.1 for the MySQL connector, `github.com/santhosh-tekuri/jsonschema/v6` v6.0.3 for the contract schemas and `github.com/sigstore/sigstore-go` v1.4.1 for keyless Sigstore bundles, imported only by `runtime/internal/dsse/keyless` (depguard), and nothing else (RL-cc7d).
- A schema change ships with its example and its test in the same change (RL-097f).
- Nothing outside the first slice is built before the milestone (RL-a00e).
