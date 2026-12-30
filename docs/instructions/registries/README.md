# Registries

The lists other docs and code point at. Each entry is what the repository holds today; planned entries are marked.

## Packages

| Name                                | Path                        | Kind                                                                | State    |
| ----------------------------------- | --------------------------- | ------------------------------------------------------------------- | -------- |
| `@baori/contract`                   | `packages/contract`         | Surface: schemas, types, validators                                 | Built    |
| `baori`                             | `packages/baori`            | Core: SDK, CLI (`bin/baori.js`), `baori/testing`                    | Planned  |
| `@baori/view`                       | `packages/view`             | Surface: the living view                                            | Planned  |
| `acme-shop`                         | `examples/acme-shop`        | Demo application                                                    | Planned  |
| `github.com/baori-ai/baori/runtime` | `runtime`                   | Go module: the guard                                                | Skeleton |
| `@baori/connector-<name>`           | `packages/connector-<name>` | Connector packages: thirty, each listed in `verified-packages.json` | Built    |

Naming (requirements 6): the core is `baori` with modules as import paths (`baori/store`, `baori/testing`); every driver is its own package named `@baori/<module>-<driver>`; surfaces keep plain names (`@baori/contract`, `@baori/view`).

## Modules

Names and slugs from `docs/instructions/rules/module-map.yml`, the sole authority.

| Slug          | Name                        | Source                      | Docs                        |
| ------------- | --------------------------- | --------------------------- | --------------------------- |
| `contract`    | The contract                | `packages/contract`         | `docs/modules/contract/`    |
| `framework`   | The framework (SDK and CLI) | `packages/baori`            | `docs/modules/framework/`   |
| `guard`       | The guard (runtime)         | `runtime`                   | `docs/modules/guard/`       |
| `living-view` | The living view             | `packages/view`             | `docs/modules/living-view/` |
| `acme-shop`   | Acme Shop (the demo)        | `examples/acme-shop`        | `docs/modules/acme-shop/`   |
| `connectors`  | Connectors                  | `packages/connector-<name>` | `docs/modules/connectors/`  |

## Instruction pages

| Page                                  | What it covers                                                        |
| ------------------------------------- | --------------------------------------------------------------------- |
| `docs/instructions/entries/README.md` | The ways into an agent: `entries/`, groups, schedules, MCP, the actor |
| `docs/instructions/keys/README.md`    | Keys: making, listing, revoking, the dev key and operator             |

## Schemas

| Id                                    | File                                   | Validator       |
| ------------------------------------- | -------------------------------------- | --------------- |
| `https://baori.ai/schema/plan.json`   | `packages/contract/schema/plan.json`   | `checkPlan`     |
| `https://baori.ai/schema/agent.json`  | `packages/contract/schema/agent.json`  | `checkManifest` |
| `https://baori.ai/schema/events.json` | `packages/contract/schema/events.json` | `checkEvent`    |

## Plan step kinds

`tool`, `ai`, `code`, `gate`, `approval`, `notify`, `wait`, `waitFor`, `agent`, `parallel`, `sequence`, `each`. Only `each` is outside the first slice.

## Events

AG-UI types: `RUN_STARTED`, `RUN_FINISHED`, `RUN_ERROR`, `STEP_STARTED`, `STEP_FINISHED`, `TOOL_CALL_START`, `TOOL_CALL_ARGS`, `TOOL_CALL_END`, `TOOL_CALL_RESULT`, `TEXT_MESSAGE_START`, `TEXT_MESSAGE_CONTENT`, `TEXT_MESSAGE_END`, `STATE_SNAPSHOT`, `CUSTOM`.

Baori `CUSTOM` names, as the schema's enum lists them (`schema/events.json`): `approval.requested`, `approval.reminded`, `approval.escalated`, `approval.answered`, `approval.skipped`, `approval.bound`, `approval.refused`, `gate.stopped`, `cost.updated`, `budget.stopped`, `data.flow`, `guard.blocked`, `notify.sent`, `agent.started`, `agent.finished`, `wait.started`, `wait.ended`, `fallback.used`, `write.sent`, `write.reconciled`, `run.parked`, `approval.expired`, `budget.raised`, `budget.finish_allowed`, `model.attempt`, `model.text`, `connector.called`.

The schema is the source of truth. `customEventNames` and the `CustomEventName` type are generated from this enum into `src/types.ts` by `npm run generate`, so they always list every name.

## Examples

| Agent                | Files                                                                   | Proven by                                 |
| -------------------- | ----------------------------------------------------------------------- | ----------------------------------------- |
| `refund` (Acme Shop) | `packages/contract/examples/refund/{agent.yaml,plan.json,events.jsonl}` | `packages/contract/test/examples.test.ts` |

The refund plan, top to bottom: `type` (ai), `unlessType` (gate), `lookups` (parallel), `fraud` (agent), `unlessFraudOk` (gate), `largeRefund` (approval), `fourEyes` (approval), `wait` (wait), `refund` (tool), `reply` (ai), `refundIssued` (notify).

## Rules

| Set                   | File                                                   | Rules |
| --------------------- | ------------------------------------------------------ | ----- |
| Constitution          | `docs/instructions/rules/baori/constitution.md`        | 14    |
| Naming grammar        | `docs/instructions/rules/baori/naming-grammar.md`      | 9     |
| Security by default   | `docs/instructions/rules/baori/security-by-default.md` | 10    |
| Code shape            | `docs/instructions/rules/baori/code-shape.md`          | 17    |
| TypeScript            | `docs/instructions/rules/baori/typescript.md`          | 27    |
| Go                    | `docs/instructions/rules/baori/go.md`                  | 22    |
| Testing               | `docs/instructions/rules/baori/testing.md`             | 13    |
| The contract          | `docs/instructions/rules/baori/contract.md`            | 8     |
| The framework surface | `docs/instructions/rules/baori/framework-surface.md`   | 12    |
| The living view       | `docs/instructions/rules/baori/living-view.md`         | 5     |
| Writing               | `docs/instructions/rules/baori/writing.md`             | 7     |

The ids sit at the end of each bullet. Why each rule exists, and which proposed rules were left to Paqad's workflow or its shared packs, is in `docs/rules-review.md`.

Rule scripts live under `.paqad/scripts/rules/baori/`: `001-no-em-dash`, `001-no-class-suffix`, `002-time-verbs-not-strings`. How they work: `docs/rules-as-scripts.md`.

## Glossary

| Term              | Meaning                                                                                                                         |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| Step              | A class extending `Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification` or `Event`; one line of a flow                       |
| Agent             | A class extending `Agent` whose `flow()` is the chain of steps                                                                  |
| `agent.yaml`      | The manifest: what the agent is and may do; default deny                                                                        |
| Plan              | The JSON an agent compiles to; what the runtime runs and the view draws                                                         |
| Guard             | The Go runtime; holds every key, makes every model call, fences outbound traffic                                                |
| Worker            | The TypeScript process that evaluates mappings, conditions and tool bodies for the guard                                        |
| Living view       | The picture drawn from the plan and played from the events                                                                      |
| Key               | A step's name in the context (`c.order`); a noun for its result                                                                 |
| Reads             | The context paths a step's mapping or condition read, recorded at build time                                                    |
| Data class        | `public`, `internal`, `personal` or `secret`, set per field                                                                     |
| Untrusted         | A flag on content from outside, carried to everything derived from it                                                           |
| Operation         | A write with a runtime-minted id; outcome `pending`, `sent`, `done`, `failed` or `unknown`                                      |
| Fakes mode        | Running with fakes only: no keys, no live I/O                                                                                   |
| Forge             | Working name of the paid platform                                                                                               |
| Acme Shop         | The demo application                                                                                                            |
| Connector package | A package `@baori/connector-<name>` that declares a vendor's tools, events and sign-in as data, with a fake                     |
| Conformance suite | The checks every connector package must pass to be listed                                                                       |
| Verified listing  | `verified-packages.json`: each listed package version with its integrity and content hash, rechecked by `npm run listing:check` |
