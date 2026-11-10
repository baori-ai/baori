# The guard (runtime)

**State:** built, and tested against both the stub worker and the real TypeScript worker from `baori/worker`. `baori dev` starts them together. **Go module:** `github.com/baori-ai/baori/runtime` (`runtime/`), Go 1.26, no dependencies.

## What it is for

The program that runs an agent's compiled plan, which developers install and never write. It is meant to hold every key, make every model call and be the only way an agent reaches anything outside. It runs the order of steps, parallel groups, gates, approvals and waits, with retries and fallbacks. It never runs user code itself: mappings, conditions and tool bodies go to the worker. The promise is "we limit what a hijacked agent can do".

## What exists today

| Feature | Docs |
| --- | --- |
| The guard command and its API | [business](../features/guard-command/business.md), [technical](../features/guard-command/technical.md), [api](../features/guard-command/api.md) |

| Package | Holds |
| --- | --- |
| `internal/plan` | Decoding a compiled plan, checking a plan file against the contract's schema, the sibling rule |
| `internal/schema` | The JSON Schema checker for plan files, run inputs, event payloads and the tests; `internal/schema/schematest` is the test-only check of an event stream |
| `internal/bind` | The digest of a write's input, and the check against its approval |
| `internal/engine` | The interpreter, and the `Worker`, `Clock` and `IDs` seams. The folder holds exactly 12 source files, the limit of RL-382b, so the next file needs another split |
| `internal/engine/scope`, `internal/engine/check` | Pure code the interpreter calls: the run context and cost total, and what the guard makes of a check on its own |
| `internal/store`, `internal/store/memory` | The `Store` interface and the memory store |
| `internal/worker`, `worker/wire`, `worker/workertest` | The worker client, its messages, the stub worker |
| `internal/events` | The event shape and the hub |
| `internal/engine/workerset` | Every worker the guard has started runs on, by generation: which is current, and what `GET /api/workers` shows |
| `internal/entries`, `internal/keys`, `internal/door` | Reading `entries.json` and `.baori/keys.json`, the dev key, and the front door: which caller may use which way in, and the fixed-window rate limit |
| `internal/connections`, `internal/engine/grant` | Reading `.baori/connections.json` with `--connections`, the per-connection exact host list for live requests and redirects, and the grant check that refuses a tool step whose connection the plan does not grant at the step's access. See [connections and config](../../../instructions/connections/README.md) |
| `internal/models/anthropic`, `internal/engine/modelcall` | The Anthropic adapter, which holds the key and calls the one fixed host at a pinned API version as a forced tool call, and the model call of an AI step: grant and budget checks, the schema check of the answer, one ask-again, one transient retry, the next model on a refusal, a `model.attempt` event per attempt and `budget.stopped`. See [models](../../../instructions/models/README.md) |
| `internal/mcp` | The MCP server, which lists exactly the agents routed mcp |
| `internal/scheduler` | Firing schedule entries from a clock tests can drive; a fired run has the schedule as its actor |
| `internal/server` | The HTTP API and SSE, the key check on every `/api/` route, the run list with each run's actor, the worker swap on reload, and serving the living view's bundle with `--view` |

## Not built yet

`each` steps (a plan with one is refused), AI steps on providers other than Anthropic ([OpenAI](https://github.com/baori-ai/baori/issues/21), [a local model](https://github.com/baori-ai/baori/issues/22)), streaming and prompt caching, DBOS and crash recovery, the sandbox and budget envelopes beyond the run money and token totals. Approval expiry, reminders and escalation are built. The list with reasons is in `docs/decisions-during-build.md`.

## Rules that govern it

- Standard library only until the DBOS compatibility spike adds the first dependency on purpose (RL-cc7d).
- The guard holds every key; the worker never holds a private key or provider credential (`docs/instructions/rules/baori/security-by-default.md`).
- An interface exists only as a driver seam named in `docs/instructions/architecture/` (RL-f3a4).

## Commands

```bash
cd runtime && go run ./cmd/guard serve
```

```bash
npm run test:go
```

## Build

`npm run runtime:build` builds `runtime/bin/baori-guard` from `./cmd/guard`.
