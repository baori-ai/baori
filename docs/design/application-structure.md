# Decision 46: application structure, vocabulary and the build order

Settled by Haider on 4 November 2026, in discussion in the design project. This supersedes the structure sketch in decision 33 and refines decision 38's file names. The repo follows this layout from the next restructure change; until then `examples/acme-shop` keeps the old flat layout.

## The rules

1. `app/` holds everything the team writes. Production code never sits at the project root. Everything else at the root is the framework's (`entries/`, `config/`, `tests/`, `skills/`, `fixtures/`, `knowledge/`, `locales/`, `storage/`, `.baori/`) or tooling (`.paqad/`, `.github/`, `docker/`, `docs/`).
2. A module is a folder under `app/` that holds kind folders, and `app/` is itself a module. Kind folders directly under `app/` are shared across modules. One level of modules only; a module that needs splitting becomes two modules. No module file, no registration.
3. The kind folders: `agents`, `steps`, `tools`, `approvals`, `notifications`, `events`, `listeners`, `checkpoints`, `schemas`, `prompts`, `lib`, plus shared-only `fakes`. A module may hold any subset.
4. Names stay unique across the application (`refund`, `lookup-order`). The module is a folder for people, the living view and the module docs, never a namespace. A clash is a compile error naming both files.
5. An agent's code file is named after its class (`Refund.ts`, per RL-0e83). The manifest keeps the fixed name `agent.yaml`, found by name the way `package.json` is.
6. Baori's vocabulary: `entries/` with `entry()` for ways in, `checkpoints/` for what every call passes (the middleware idea), `fakes/` for the in-process fake systems, `locales/` for translations. `app/`, `storage/`, `config/` and `tests/` keep their common names.
7. No schedule strings. Scheduling is fluent time verbs extending RL-c6bf: `entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')`, `.weekdays().at(9, 30)`, `.everyMinutes(15)`. `.at()` takes numbers. Duration strings stay in `agent.yaml` only.
8. Connections are the one reusable concept. A driver is code (a package such as `@baori/storage-s3`). A connection is a named, configured instance of a driver with its secrets, declared in `config/connections.ts` with values from env. A usage names a connection: storage, memory, knowledge, notifications, models and tools all point at connections, so one S3 connection can serve file storage and a knowledge source at once, and two connections to one driver are fine. Connections are the only layer holding credentials and the layer the guard allow-lists hosts on. The framework computes which connections are missing and says so (`baori doctor`, the console, grey or green dots on the living view).
9. `config/connections.ts` is one file: the security perimeter on one page. Escape hatch for a giant application: a `config/connections/` directory merges one connection per file; the CLI always shows the merged one-page view.
10. Config layering: `.env` holds values and is never committed (`.env.example` is), `config/*.ts` holds shape and defaults and is the only place that reads env, and code uses named keys only. A rule script flags `process.env` outside `config/`. The dev command writes `.baori/config.d.ts` so keys are typed.
11. Entries carry auth. The default is `api-key`; the other identity kinds are `user` (the application's own login or SSO), `client` (an MCP client over OAuth, carrying its user), `system` (a signed webhook or a schedule) and `none` (localhost only, warned). The identity that starts a run is `c.actor` in the context. The manifest's `entry:` lists the kinds an agent may be reached by, `entries/` binds them, and the compiler cross-checks the two the way it cross-checks tools.
12. Checkpoints are declared globally in `baori.config.ts`, per entry group, or per agent (`checkpoints: [redact-pii, audit]` in `agent.yaml`). The classes live in `checkpoints/`; the guard enforces them.
13. `lib/` holds plain pure code. Nothing in `lib/` extends a Baori base class or touches the network, the clock, the environment or the filesystem (the RL-ea39 seams). Shared code climbs three levels: a module's own `lib/`, then `app/lib/`, then a package such as `@acme/baori-money`.
14. Tests live in `tests/` mirroring `app/`, with `tests/factories/` generated from the schemas. Fixtures stay in `fixtures/`.
15. A cross-module import is a rule-script warning, not a loader error. Sharing code never shares permissions; permissions stay per `agent.yaml`.
16. A prompt path resolves from the module folder: `prompts/classify-ticket.md` in a support step reads `app/support/prompts/`.
17. The noun stays Agent. An agent is the unit of trust (job, input, output, permissions, budget, owner, entries), whatever runs inside it. `flow()` is how it decides today; an autonomous body later is another body under the same contract, never a second noun.

## The tree

```
my-app/
  app/
    support/
      agents/
        refund/
          Refund.ts
          agent.yaml
        fraud-check/
          FraudCheck.ts
          agent.yaml
      steps/
      tools/
      approvals/
      notifications/
      events/
      listeners/
      checkpoints/
      schemas/
      prompts/
      lib/
    finance/
      agents/
      steps/
      tools/
      notifications/
      prompts/
    agents/
    steps/
    tools/
    checkpoints/
    events/
    listeners/
    schemas/
    fakes/
    prompts/
    lib/
  entries/
    agents.ts
  config/
    connections.ts
    auth.ts
    models.ts
    storage.ts
    memory.ts
    knowledge.ts
    cache.ts
    notifications.ts
    logging.ts
  locales/
    en/
    nl/
  knowledge/
    policies/
  skills/
  storage/
    app/
  web/
  tests/
    support/
    finance/
    factories/
  fixtures/
  docs/
  .baori/
  .paqad/
  baori.config.ts
  .env
  .env.example
  package.json
  tsconfig.json
  AGENTS.md
  CLAUDE.md
  README.md
```

## How it reads

```ts
entry(['http:/refunds', 'mcp', 'webhook:zendesk'], Refund)
entry.webhook('zendesk', Refund).signedWith('zendesk')
entry.schedule(NightlyReport).daily().at(6).in('Europe/Amsterdam')
entry.group({ prefix: 'support', by: 'api-key:support', rateLimit: '60/min' }, () => {
  entry(['http', 'mcp'], OrderStatus)
})
```

```yaml
entry: [http, mcp, webhook:zendesk]
checkpoints: [redact-pii, audit]
connections: [shop:read, payments:write, slack:write]
memory: { conversation: 30d }
knowledge: [policies]
```

The last two lines are this decision's sketch, not what the check accepts today: `memory` and `knowledge` items are closed objects with no fields until those fields are designed, so an agent file holding either line is refused.

```ts
export default defineConnections({
  postgres: { driver: 'postgres', url: env('DATABASE_URL') },
  s3: { driver: 's3', bucket: env('AWS_BUCKET'), region: env('AWS_REGION') },
  slack: { driver: 'slack', token: env('SLACK_TOKEN') },
  anthropic: { driver: 'anthropic', key: env('ANTHROPIC_API_KEY') },
  shop: { driver: 'http', hosts: ['api.acme-shop.example'] },
})
```

## Homes this settles

Middleware goes to `checkpoints/`. Events and listeners get `events/` and `listeners/`. Global failure handling is `onFailed` in `baori.config.ts`, overridden per agent. `baori.config.ts` is the bootstrap: wiring, not values. A team command is an entry (`entry.command(...)`), not a folder. Storage is `config/storage.ts` plus `storage/`. Factories are `tests/factories/`. Localisation is `locales/` plus `c.locale`. Memory is `config/memory.ts` plus `memory:` in the manifest, scoped to `c.actor`. Knowledge is `knowledge/` plus `config/knowledge.ts` plus `knowledge:` in the manifest. Cache is `config/cache.ts` plus `.cached('1h')`. Model fallback is a list per model name in `config/models.ts`; the manifest keeps naming `cheap` and `strong`.

## What the restructure changes in this repo

1. `packages/baori/src/project/load-project.ts`: resolve `app/` under the root and refuse to compile without it; find agents by `app/**/agents/<name>/agent.yaml` at depth one or two; load the class file named after the agent's PascalCase name; build the tool index from `app/**/tools/*.ts` and fail on a duplicate key; record each agent's module for prompt resolution and the plan.
2. `packages/baori/src/compile/compile-agent.ts`: the default module path becomes the agent folder's class file.
3. `@baori/contract`: one optional `module` string on the plan, so the living view groups without re-reading the project.
4. `examples/acme-shop`: the eight folders move under `app/`, `agent.ts` becomes `Refund.ts` and `FraudCheck.ts`, `systems/` becomes `app/fakes/`, `test/` becomes `tests/`. One compiler fixture gains two modules, a shared step and a deliberate tool-name clash.
5. Rule scripts: production code only under `app/`; the cross-module import warning; the two `lib/` purity rules; `process.env` outside `config/`; an open entry warned and refused for any target but localhost. `docs/instructions/rules/baori/code-shape.md` and `security-by-default.md` take the new rules.

## The build order after the restructure

Measured against the first-slice milestone in `docs/design/first-slice-v3.md` section 6.

1. **The restructure above.** Cheapest now; every later piece would hardcode the old paths.
2. **The worker.** Built by change 01M6NMPKCAZH3ZXR5FAAFA6Z0N, which had not merged when this line was written. `startWorker` from `baori/worker` runs mappings, conditions, tool bodies and AI fakes for `guard serve`, and `baori/testing` holds the fakes. No shipped command starts it yet; that is step 3. It closed two mediums on the same surface: a trusted false from the worker skipping an approval on a large write (TD-01M6KB1M5QFV59YJV1SDW6ZXWX, with the routes still open moved to TD-01M6NTKQPM705NT2X6K7FVV01V) and the unenforced approval `within` (TD-01M6KW9Y2QK28M1Q7K6JYGRNXT).
3. **The CLI.** Built by change 01M6PK1RMJMKXPXG5DJE1J9EYT: `bin/baori.js` with `baori build`, which writes `.baori/plans/` and prints the declared-but-unused warnings, and `baori dev`, which starts the guard and the worker and prints how to run on fakes. Not all of this step is done: driver discovery, `readsPartial` and the output-growth note moved to TD-01M6PS24814ETGHPAQYT41T2W4, and the view comes with step 4. It closed TD-01M6NTKQPM705NT2X6K7FVV01V, with the routes still open moved to TD-01M6PS23KMSZ2X5NFE6V9VJV53.
4. **The living view.** Built by change 01M6SA4J054A0YTSTVKN5Q7YD9, which had not merged when this line was written: `packages/view`, served by the guard, with the link printed by `baori dev`. It completes the milestone as section 6 of [the first slice](first-slice-v3.md) states it: the flow compiles to the plan, plays on fakes, pauses for an approval and continues with a changed amount, within 60 seconds. `test/living-view-acceptance.test.ts` holds that on warm builds, so a cold `go build` is outside its clock. The milestone does not claim safe recovery or race-free approvals; those claims open when their tests pass in step 7 of that design.
5. **Entries.** Built by change 01M6TJ4X618HFMHNTRZMD6V5N6: `entries/` with `entry()` for http, mcp and schedule, the auth kinds api-key and none (localhost, `.public()`), groups, `c.actor`, the manifest cross-check, `baori entries:list`, `baori key:create`, `key:list` and `key:revoke`. The guard enforces them at the front door: every `/api/` route needs a key (the dev key in fakes mode, or `operator`), an MCP server, a scheduler and a token bucket per caller per route, with a burst. Change 01M75RJ5T9SBM8QM2XC7J82AEV added signed webhooks (auth kind signature, checked against a connection's secret), repeated calls answered once by idempotency key, and inbound output checks; it closed TD-01M6TWBPCQ0WTF1CB7HZKV79JY, TD-01M6TWBR5CF7WSHS7R9W7EWW7J, TD-01M6TWBRREN9H611NFYQA64GR5 and TD-01M6TWBSBBABJ0QAFQNSQB430F. Later work is in TD-01M6TWBPZVVWACE7A3FR5DWQ1W (user and client), TD-01M6TWBQJR2E8PGXCV2PM511YJ (chat and intents) and TD-01M6TWBSY4YGEJG4XGJFJ6G73G (schedule catch-up).
6. **Connections and config layering.** Built by change 01M70B75B8TAMCY9ZFP9G8VYVM: `config/connections.ts` (or `config/connections/`) with `defineConnections` and `env()`, compiled to `.baori/connections.json`, `.env.example` and `.baori/config.d.ts`; `connections:` grants in `agent.yaml`, checked against each tool's declared connection at build and again by the guard at execute; per-connection hosts in live mode; and `baori doctor`. Real service drivers, the usage families and the view's connection dots are later work, in [the connections page](../instructions/connections/README.md).
