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
| `internal/worker`, `worker/wire`, `worker/workertest` | The worker client, its messages, the stub worker. The real worker runs each call in its own sealed child, with fakes on a fake host. At worker start the project's loadable files are copied beside the worker's scratch (packages and recorded answers linked), and every call child and the fake host start from that copy, so a rebuild leaves a running worker on its old code; `/health` answers 503 only once the fake host has died |
| `internal/events` | The event shape and the hub |
| `internal/engine/workerset` | Every worker the guard has started runs on, by generation: which is current, and what `GET /api/workers` shows |
| `internal/entries`, `internal/keys`, `internal/door` | Reading `entries.json` and `.baori/keys.json`, the dev key, and the front door: which caller may use which way in, webhook signature checks, answering a repeated call once by its idempotency key, and the token-bucket rate limit with its burst. The `hubspot-v3` check signs the configured public address (`--console`), or the address the guard actually bound when none is set, never a delivery's Host header |
| `internal/connections`, `internal/engine/grant` | Reading `.baori/connections.json` with `--connections`, the per-connection exact host list for live requests and redirects, and the grant check that refuses a tool step whose connection the plan does not grant at the step's access. See [connections and config](../../../instructions/connections/README.md) |
| `internal/models/anthropic`, `internal/models/openai`, `internal/models/local`, `internal/models/chat`, `internal/engine/modelcall` | The Anthropic, OpenAI and local model drivers (the last two share the chat-completions code in `chat`), which hold the key, call one fixed host, stream the answer as `model.text` and, for Anthropic, mark the stable prompt for caching, and the model call of an AI step: grant and budget checks, the schema check of the answer, one ask-again, one transient retry, the next model on a refusal, a `model.attempt` event per attempt and `budget.stopped`. See [models](../../../instructions/models/README.md) |
| `internal/connector`, `internal/mcp/client` | The outbound MCP client and what calls an MCP connection's tools for a live guard: the key is read from the guard's environment, the answer is checked against the pinned output schema, and the key's value is taken out of it. `internal/connections` also reads `.baori/tools.json`, and `internal/engine/grant` refuses a connector tool the build did not compile. Tools of an API description or a connector package are called live from the request block the build gives each tool: pinned public addresses only, declared ports, no redirects, a size cap, read retries inside the step's deadline and write retries only through an idempotency key. In live mode the guard lists `reach` with its agents. See [running connectors live](../../../instructions/connectors/live.md). See [connectors](../../../instructions/connectors/README.md) |
| `internal/engine/ledger`, `internal/store/spend` | The budget ledger: reserve before a call and settle after, for run and month money, tokens, steps and time, and the append-only month record `.baori/spend.jsonl`. A run can park at its budget and wait for `POST /api/runs/{id}/budget` |
| `internal/approvers`, `internal/channels`, `internal/channels/slack`, `internal/channels/channeltest` | Approval channels: reading `.baori/approvers.json` with `--approvers` and who is eligible to answer a gate, the card a channel posts and updates for a waiting approval, signature checks on a channel's answer, the desk that hands a verified answer to the engine (a refused one, including a remote answer the gate does not allow, emits `approval.answer_refused`; the approver's name is shown on the console and the view), reminders, the Slack driver, and the fake channel tests use. `--console` names the address a card's run page link opens. See [approval channels](../../../instructions/approval-channels/README.md) |
| `internal/mcp` | The MCP server, which lists exactly the agents routed mcp |
| `internal/scheduler` | Firing schedule entries from a clock tests can drive; a fired run has the schedule as its actor |
| `internal/memory`, `internal/memory/wire`, `internal/memory/fake`, `internal/memory/conformance`, `internal/engine/memorystep` | Memory: the guard's rules for a typed record per subject (merge, count, capped append, size cap, trust per field, operation ids, retention, the "do not remember" marker), the subject digest and the sealing of personal fields under `BAORI_MEMORY_KEY`, the `memory: 1` wire, the fake driver, the conformance suite, and the recall, remember and forget lines with their `memory.*` events. A memory line's events never carry a personal field; only the run holds it. See [drivers](../../../instructions/drivers/README.md) |
| `internal/knowledge`, `internal/knowledge/wire`, `internal/knowledge/fake`, `internal/knowledge/conformance`, `internal/engine/knowledgestep` | Knowledge: cutting documents by structure with their addresses, the data class of a set, its sources and documents, ranking and filling the budget with whole passages, marking every passage untrusted, reading a folder source in fakes mode, the `knowledge: 1` wire, the fake driver, the conformance suite, and the search line with `knowledge.searched` and `knowledge.synced` |
| `internal/engine/hidden`, `internal/subjects` | What a run's events and logs never carry in clear: every subject id a memory or knowledge line names, shown as its digest, and every personal field value a memory line recalls or remembers, shown as `hidden:personal` from that line on. `subject:show` and `subject:erase` behind an admin key, audited, reaching memory, knowledge and run history |
| `internal/signin`, `internal/store/tokens` | Connection sign-in: the guard serves the start and back pages at `<console>/sign-in/back`, swaps the code for a token, keeps it sealed in its store per installation or per end user, renews it and withdraws it, and a person tool call uses the token of the run's actor. No refresh token is read from the environment. See [signing in to a connection](../../../instructions/connectors/sign-in.md) |
| `internal/server` | The HTTP API and SSE, the key check on every `/api/` route, the run list with each run's actor, the worker swap on reload, and serving the living view's bundle with `--view` |

## Not built yet

`each` steps (a plan with one is refused), DBOS and crash recovery, and the sandbox. Approval expiry, reminders and escalation are built. The list with reasons is in `docs/decisions-during-build.md`.

## Rules that govern it

- Standard library plus the two store modules, `modernc.org/sqlite` and `github.com/jackc/pgx/v5`, and nothing else (RL-cc7d).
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

Knowledge sets, their search, sync and schedule are their own module: see [knowledge](../../knowledge/index/summary.md).
