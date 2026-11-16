# Rules analysis (3 November 2026)

Every rule under `docs/instructions/rules/` (475), checked against `docs/requirements.md`, the repository as it is and the tools already installed, and classified in `docs/instructions/rules/rule-script-map.yml`. This page is the readable form of that map; the map is the record paqad reads.

## How the rules are enforced

Baori is written mostly by AI, so a rule only holds when code checks it. The order of preference:

1. An established tool already in the repository (ESLint, `tsc`, Prettier, knip, jscpd, golangci-lint, gofumpt, goimports). Editors, git hooks and contributors all see it, and it costs nothing to keep.
2. A paqad rule script, only for a Baori rule no tool can express. It runs before an edit lands and at the end of every turn. Its message names the rule, says what is wrong, and gives the fix in one sentence, so the agent corrects itself without a person.
3. A test, for behaviour a static scan cannot see (the compiler refuses a widening manifest, `seq` has no gaps).
4. Review, where a script can only flag candidates. It warns and never blocks, because a check that blocks valid code slows the agent without improving the result.
5. Read and follow, for judgement no script can decide. These stay in the rule files the agent loads.

A rule that repeats another is enforced once, through the Baori version. A rule that does not apply to Baori yet is parked with the condition that brings it back.

## Summary

| How                                      | Rules   | Map kind                     |
| ---------------------------------------- | ------- | ---------------------------- |
| Already enforced by a tool               | 61      | deterministic, `enforced_by` |
| Script to write now                      | 40      | deterministic                |
| Script to write once the code exists     | 11      | deterministic                |
| Proved by a test                         | 12      | unverifiable (static)        |
| Review, warns                            | 60      | heuristic                    |
| Read and follow                          | 40      | unverifiable                 |
| Duplicate, enforced once elsewhere       | 28      | unverifiable                 |
| Parked, not applicable yet               | 26      | unverifiable                 |
| Superseded by a Baori rule               | 3       | unverifiable                 |
| Steps of paqad workflows, not code rules | 194     | unverifiable                 |
| **Total**                                | **475** |                              |

## Decisions taken

- Conflict: real-system integration tests (RL-b517) against fakes at the boundary (RL-b815, RL-bf60). The Baori rules win: the gate runs on fakes with no key. Decision `D-01M6GNW12JWWX9GAE296VM7CKX`.
- Conflict: `TypeError` and `RangeError` for invalid input (RL-a47d) against `BuildError` (RL-6d9c, RL-8a72). Scoped: `BuildError` in compiler and dev-command code, `TypeError` or `RangeError` in other exported functions. Decision `D-01M6GNW1C8D35P0G13YKFHHGJ5`.
- Two rule ids were each used by two rules. The Baori rules keep theirs (RL-6c84, RL-d1f5), since `docs/rules-review.md` refers to them; the paqad pack rules were given RL-6c840 and RL-d1f57.
- CJS dual builds (RL-72cb) are superseded by ESM only (RL-c21b); `pnpm audit` (RL-a921) by `npm run vulncheck`.
- Publishing and release rules (changelog, changesets, tags, breaking-change list, bundle size, peer-version CI) are parked until the first release; analytics instrumentation is parked because Baori ships no product analytics.

## Tool configuration to add

Each is a change to shared tool configuration, so each goes in its own commit (RL-a874). They close gaps in rules a tool already half covers.

| Gap                                                      | Rule             | Change                                                                                                               |
| -------------------------------------------------------- | ---------------- | -------------------------------------------------------------------------------------------------------------------- |
| `eval` and `new Function` are not banned                 | RL-2940          | ESLint `no-eval`, `no-new-func`                                                                                      |
| Identifier shape is unchecked                            | RL-d536          | ESLint `@typescript-eslint/naming-convention` (no `I` prefix, no leading or trailing underscore) instead of a script |
| Non-null assertions fail in tests, which the rule allows | RL-a240          | Turn off `@typescript-eslint/no-non-null-assertion` in the `**/*.test.ts` override                                   |
| Go files have no 300-line limit                          | RL-8fa9          | revive `file-length-limit` (max 300, skip comments and blank lines)                                                  |
| `os.Exit` outside `main`                                 | RL-7083          | revive `deep-exit`                                                                                                   |
| A context stored in a struct                             | RL-2f91          | golangci-lint `containedctx`                                                                                         |
| Go tests run without the race detector or coverage       | RL-f26f, RL-0b2d | `test:go` becomes `go test -race -covermode=atomic -coverprofile=... ./...` with the 95% floor                       |
| The coverage floor is only on `@baori/contract`          | RL-0b2d          | The same thresholds in every package test script once it has source                                                  |
| `--no-verify` can be typed                               | RL-469f          | Deny `git commit --no-verify` and `git push --no-verify` in `.claude/settings.json`                                  |

Repository facts the scripts will flag on their first run: no package declares `sideEffects: false` (RL-98fd), and `examples/acme-shop` keeps its tests in `tests/` instead of `test/` (RL-8fca).

## Scripts

Registered and running (40 rules, 41 scripts, all passing their fixtures): RL-3a5b, RL-36d9, RL-c6bf, RL-7b98 (one script for TypeScript, one for Go), RL-382b, RL-8808, RL-097f, RL-cc7d, RL-067b, RL-8b38, RL-6288, RL-8498, RL-c21b, RL-036d, RL-ea87, RL-22dd, RL-c408, RL-d225, RL-f26f, RL-cdbf, RL-0b2d, RL-eff2, RL-8fca, RL-1095, RL-fc32, RL-7fa3, RL-1fea, RL-c244, RL-0862, RL-7e6e, RL-030b, RL-32b5, RL-6298, RL-8b44, RL-bd6f, RL-323a, RL-3d8c, RL-ea76, RL-e536, RL-98fd. RL-d536 goes to ESLint configuration instead of a script.

Run over the whole tree on 3 November 2026, they report 81 findings, all genuine: open objects in the three schemas (RL-8b38, 23; the events schema accepts an unknown field), enum values and step kinds in no example (RL-6288, 48), filler words in two docs (RL-323a, 4), no package README (RL-bd6f), no `sideEffects` (RL-98fd, 3), `.env` missing from `.gitignore` (RL-ea76) and no `-race` on the Go tests (RL-f26f).

To write once the compiler, view, tools or drivers exist (11): RL-567a, RL-6d9c, RL-65de, RL-17d3, RL-e7f2, RL-a6a7, RL-5931, RL-0527, RL-1e8e, RL-384f, RL-5a29.

## Every rule

### _shared/canonical-docs.md

| Id      | Rule                                                                                                                   | How                              | Note                                                                      |
| ------- | ---------------------------------------------------------------------------------------------------------------------- | -------------------------------- | ------------------------------------------------------------------------- |
| RL-95d9 | Treat `docs/` as the authoritative description of current system behavior; when code and docs disagree, resolve the... | Read and follow                  | docs-versus-code judgement; the paqad documentation_sync stage acts on it |
| RL-6477 | Keep each module's docs scoped to that module and complete enough to act on without reading the source.                | Read and follow                  | scope and completeness of module docs is editorial                        |
| RL-6f86 | Update the docs that describe an area in the same change that alters its behavior.                                     | Tool: `paqad:documentation-sync` |                                                                           |

### _shared/constitution.md

| Id      | Rule                                                                                                                    | How                                                | Note                                               |
| ------- | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------- | -------------------------------------------------- |
| RL-787a | Before changing an area, read its module and feature docs under `docs/`; reflect any behavior change back into those... | Tool: `paqad:planning`, `paqad:documentation-sync` |                                                    |
| RL-b228 | Change only what the request requires. Do not refactor, reformat, or rename unrelated code in the same change.          | Same as RL-b2e3                                    |                                                    |
| RL-7017 | Preserve user-authored files and content. Do not overwrite or delete them without explicit instruction.                 | Read and follow                                    | agent conduct; the harness asks before overwriting |
| RL-3d12 | Pair every behavior change with tests, and run them before treating the work as done.                                   | Same as RL-ad8f                                    |                                                    |
| RL-6352 | When a requirement is ambiguous, or an action is risky or hard to reverse, stop and ask instead of guessing.            | Read and follow                                    | agent conduct; the decision pause covers it        |

### _shared/design-system.md

| Id      | Rule                                                                                                                   | How                       | Note |
| ------- | ---------------------------------------------------------------------------------------------------------------------- | ------------------------- | ---- |
| RL-513a | Before proposing any UI change (component, screen, style, layout), check whether `docs/instructions/design-system/`... | Tool: `paqad:design-test` |      |
| RL-e370 | If it exists, read `tokens.md`, `components.md`, and `patterns.md` before writing code. All colours, spacing,...       | Tool: `paqad:design-test` |      |
| RL-e36e | Do not introduce design tokens, component variants, or style values that contradict the documented design system....   | Tool: `paqad:design-test` |      |
| RL-e0f2 | If `docs/instructions/design-system/` does not exist, follow general good-practice UI conventions and keep values...   | Tool: `paqad:design-test` |      |
| RL-47b1 | `docs/instructions/design-system/` is the single source of truth for UI design decisions; it takes precedence over...  | Tool: `paqad:design-test` |      |

### _shared/documentation.md

| Id      | Rule                                                                                                                    | How                              | Note                                                                          |
| ------- | ----------------------------------------------------------------------------------------------------------------------- | -------------------------------- | ----------------------------------------------------------------------------- |
| RL-e6b1 | Keep `docs/` consistent with the code: update the affected module, flow, API, and error docs in the same change that... | Tool: `paqad:documentation-sync` |                                                                               |
| RL-0b31 | Validate the real stack from manifests (`package.json`, `composer.json`, and equivalents) before documenting it; fix... | Read and follow                  | stack validation is done when documenting; docs/instructions/stack records it |
| RL-5fb6 | Document specs, flows, API contracts, integrations, and error cases together so they don't drift apart.                 | Read and follow                  | documentation completeness is editorial                                       |
| RL-e10c | Keep glossary and domain terms consistent with the language used in the code.                                           | Read and follow                  | terminology consistency is editorial                                          |

### _shared/observability.md

| Id      | Rule                                                                                                                | How             | Note                               |
| ------- | ------------------------------------------------------------------------------------------------------------------- | --------------- | ---------------------------------- |
| RL-6f5e | Log meaningful events with enough structured context (identifiers, operation, outcome) to trace a request or job... | Same as RL-467e |                                    |
| RL-493d | Never log secrets, credentials, or personal data.                                                                   | Same as RL-467e | redaction list                     |
| RL-6a20 | Fail loudly: surface errors with actionable messages and do not swallow exceptions silently.                        | Same as RL-8a72 |                                    |
| RL-3f55 | Make externally observable failures diagnosable from logs and metrics alone, without reproducing locally.           | Read and follow | diagnosability is judged in review |

### _shared/performance.md

| Id      | Rule                                                                                        | How             | Note                                                  |
| ------- | ------------------------------------------------------------------------------------------- | --------------- | ----------------------------------------------------- |
| RL-dce5 | Measure before optimizing: base performance changes on a profile or benchmark, not a guess. | Read and follow | engineering conduct; benchmarks in RL-a5f1            |
| RL-3d44 | Avoid N+1 queries and unbounded result sets; paginate, batch, and stream large work.        | Review (warns)  | flag unbounded queries once the store exists          |
| RL-5d76 | Cache only with a clear invalidation story; prefer correctness over a fragile cache.        | Read and follow | a cache needs an invalidation story, judged in review |
| RL-a48c | Keep hot paths free of avoidable allocation and repeated I/O.                               | Same as RL-a5f1 |                                                       |

### _shared/pipeline.md

| Id      | Rule                                                                                        | How                  | Note                               |
| ------- | ------------------------------------------------------------------------------------------- | -------------------- | ---------------------------------- |
| RL-363b | Treat a change as deliverable only when format, tests, and build all pass locally.          | Tool: `paqad:checks` |                                    |
| RL-0642 | Stop and fix on the first failing gate; do not stack new work on a broken base.             | Tool: `paqad:checks` |                                    |
| RL-50fa | Keep each commit scoped to one coherent step so it can be reviewed and reverted on its own. | Read and follow      | commit scope is judged at delivery |

### _shared/security.md

| Id       | Rule                                                                                                                 | How                         | Note                                                                                        |
| -------- | -------------------------------------------------------------------------------------------------------------------- | --------------------------- | ------------------------------------------------------------------------------------------- |
| RL-6c840 | Never commit secrets, credentials, or tokens. Load them from environment variables or a secrets manager, and keep... | Same as RL-cdbf             |                                                                                             |
| RL-fac9  | Validate and sanitize all external input at the trust boundary before using it.                                      | Review (warns)              | flag JSON.parse or external input not passed through a schema check                         |
| RL-4890  | Use parameterized queries and prepared statements; never assemble SQL, shell commands, or HTML by concatenating...   | Tool: `golangci-lint:gosec` | TS has no SQL or shell today                                                                |
| RL-0c4f  | Enforce authentication and authorization on every non-public entry point; default to deny.                           | Review (warns)              | flag a guard or console HTTP handler without an auth check                                  |
| RL-fe8d  | Apply least privilege to integrations, tokens, and file/database access.                                             | Read and follow             | least privilege is a design judgement; RL-b6bf and agent.yaml narrowing cover the framework |
| RL-a1db  | Confirm destructive or irreversible operations before running them.                                                  | Read and follow             | agent conduct                                                                               |

### _shared/testing.md

| Id      | Rule                                                                                                                   | How                  | Note                                                                  |
| ------- | ---------------------------------------------------------------------------------------------------------------------- | -------------------- | --------------------------------------------------------------------- |
| RL-3143 | Add or update tests for every behavior change, in the same change.                                                     | Same as RL-ad8f      |                                                                       |
| RL-365a | Cover failure and edge paths, not only the happy path.                                                                 | Same as RL-0b2d      | 95% branch coverage backs it                                          |
| RL-2efa | Keep tests deterministic and isolated: no reliance on network, real clocks, shared state, or test execution order.     | Same as RL-bf60      | with RL-7fa3 for time                                                 |
| RL-83fd | Assert on observable behavior and outputs, not private implementation details.                                         | Review (warns)       | flag tests that import from another module's internals                |
| RL-6d7a | When code resolves real shipped resources (packs, templates, runtime roots, bundled assets), add a test that loads...  | Review (warns)       | flag a loader of shipped files with no test that loads the real files |
| RL-a754 | Run the narrowest relevant suite while iterating, then the full gate before treating the work as done; maintain the... | Tool: `paqad:checks` |                                                                       |

### baori/code-shape.md

| Id      | Rule                                                                                                                     | How                                                                                                                                                                               | Note                                                                                          |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| RL-7b98 | No comments inside code. A comment is allowed only as a doc comment directly above a declaration (`/** ... */` in...     | Script now                                                                                                                                                                        | TS AST and Go comment positions; doc comments, directives and the generated header pass       |
| RL-8fa9 | A TypeScript source file has at most 150 lines of code, blank lines and comments excluded; a Go source file at most...   | Tool: `eslint:max-lines`                                                                                                                                                          | Go 300-line limit has no linter: add revive file-length-limit                                 |
| RL-786d | A function or method has at most 40 lines, a cyclomatic complexity of at most 10 and a nesting depth of at most 3. In... | Tool: `eslint:max-lines-per-function`, `eslint:complexity`, `eslint:max-depth`, `golangci-lint:funlen`, `golangci-lint:gocyclo`, `golangci-lint:gocognit`, `golangci-lint:nestif` |                                                                                               |
| RL-6cd9 | A function takes at most 3 parameters; more go in one options object (TypeScript) or one options struct (Go). An...      | Tool: `eslint:max-params`                                                                                                                                                         | boolean parameter on an exported function is not covered: small script                        |
| RL-006d | Callbacks nest at most 2 deep.                                                                                           | Tool: `eslint:max-nested-callbacks`                                                                                                                                               |                                                                                               |
| RL-cf12 | A line is at most 100 characters in TypeScript and 120 in Go.                                                            | Tool: `prettier`, `golangci-lint:lll`                                                                                                                                             |                                                                                               |
| RL-0e83 | One exported class or one concept per file, and the file is named after it: kebab-case for a module...                   | Review (warns)                                                                                                                                                                    | file name casing is checkable; "one concept" needs judgement                                  |
| RL-382b | A directory holds at most 12 source files before it is split into sub-directories.                                       | Script now                                                                                                                                                                        | count source files per directory                                                              |
| RL-8b61 | A block of 10 or more lines MUST NOT appear twice; a literal used in three files becomes one named constant.             | Tool: `jscpd`, `golangci-lint:dupl`, `golangci-lint:goconst`                                                                                                                      |                                                                                               |
| RL-8e0b | Return early: handle errors and edge cases first, and never write `else` after a `return`.                               | Tool: `eslint:no-else-return`, `golangci-lint:revive`                                                                                                                             |                                                                                               |
| RL-e61f | Parameters are never reassigned or mutated; a function returns a new value instead.                                      | Tool: `eslint:no-param-reassign`                                                                                                                                                  |                                                                                               |
| RL-f3a4 | No interface or abstract base with a single implementation, unless it is a driver seam (store, notifier, broadcaster,... | Review (warns)                                                                                                                                                                    | flag an interface or abstract class with one implementer outside the named seams              |
| RL-6bdb | A subclass MUST NOT throw "not supported" or "not implemented" from a method it inherits.                                | Review (warns)                                                                                                                                                                    | flag "not supported" or "not implemented" throws inside a subclass                            |
| RL-88c9 | Behaviour varies by a subclass override or a driver package, never by a growing `switch` on a type string. A `switch`... | Review (warns)                                                                                                                                                                    | flag a switch on a type or kind string outside the compiler, executor and view                |
| RL-567a | Framework code depends on a module's contract, never on a driver: nothing under `packages/baori`, `packages/view` or...  | Script once the code exists                                                                                                                                                       | no import of a @baori/<module>-<driver> package from packages/baori, packages/view or runtime |
| RL-7dc9 | A class a developer writes extends exactly one Baori base class directly; Baori's own inheritance is at most two...      | Review (warns)                                                                                                                                                                    | flag inheritance deeper than two levels                                                       |
| RL-ea39 | Code that reads the clock, random numbers, the environment, the filesystem or the network sits behind one named seam...  | Review (warns)                                                                                                                                                                    | flag Date.now, Math.random, process.env, node:fs and fetch outside the seam modules           |

### baori/constitution.md

| Id      | Rule                                                                                                                     | How                         | Note                                                                                                        |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------- | ----------------------------------------------------------------------------------------------------------- |
| RL-8808 | More code, less AI. If code can do it, code does it. The framework itself never calls a model: nothing under...          | Script now                  | no model provider SDK in any package.json or import, no model API host under packages/ or runtime/          |
| RL-1c9b | Nothing new to learn beyond step, agent and `agent.yaml`. A public API must be something a TypeScript developer...       | Read and follow             | a new public concept is a design judgement, recorded as a decision                                          |
| RL-6887 | Every piece is visible on the living view. A step kind, status, event or setting that the view cannot draw is not...     | Same as RL-5931             | the checkable part is every kind and event drawn                                                            |
| RL-b6bf | Defaults never make something more permissive. A default for access, hosts, data classes, risk, budgets or approvals...  | Review (warns)              | flag a default that widens access, hosts, data classes, risk, budgets or approvals; proved by RL-b113 tests |
| RL-6d9c | Every build error is a sentence that says the fix. The compiler raises `BuildError` with a message a person can act...   | Script once the code exists | no bare `throw new Error` in compiler or dev-command code                                                   |
| RL-097f | The contract is the source of truth. A change to a schema under `packages/contract/schema/` ships in the same change...  | Script now                  | types.ts equals the generator output; a schema change ships with an example and a test                      |
| RL-5511 | A hand-written plan and the compiled plan of the same agent are identical. The refund example in...                      | Test                        | a compiler test compares the compiled refund plan with examples/refund/plan.json                            |
| RL-cc7d | The Go runtime uses the standard library only in the first slice. `runtime/go.mod` MUST NOT list a dependency before...  | Script now                  | runtime/go.mod has no require block (depguard already blocks non-standard imports)                          |
| RL-3a5b | No em dashes anywhere: not in code, comments, docs, error messages, generated files or commit messages. Use a comma,...  | Script now                  | script written: constitution/001-no-em-dash.mjs, not yet registered                                         |
| RL-b2e3 | Change only what the request requires. MUST NOT refactor, reformat, rename or reorder unrelated code in the same change. | Read and follow             | scope is judged in the paqad review stage (RL-3b88)                                                         |
| RL-ad8f | Pair every behaviour change with a test that exercises it, and run that test before calling the work done. A step of...  | Review (warns)              | flag a changed source file with no changed test; paqad checks run the tests                                 |
| RL-a00e | Do not widen the first slice. `each`, `branch`, `race`, `group`, `repeat`, durability on DBOS, real model calls, the...  | Review (warns)              | flag each, branch, race, group, repeat or DBOS appearing in the SDK or runtime                              |
| RL-469f | MUST NOT commit with `--no-verify` or otherwise skip the hooks and gates; a failing check is fixed, not bypassed.        | Read and follow             | a commit flag is not in the tree; deny `git commit --no-verify` in .claude/settings.json                    |
| RL-a874 | A change to shared tool configuration (`tsconfig.base.json`, the root ESLint and Prettier configs, the Go lint...        | Review (warns)              | flag a change set that mixes shared tool configuration with other files                                     |

### baori/contract.md

| Id      | Rule                                                                                                                    | How                                               | Note                                                                                |
| ------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------- | ----------------------------------------------------------------------------------- |
| RL-067b | Every schema uses the JSON Schema 2020-12 dialect and has the id `https://baori.ai/schema/<name>.json`.                 | Script now                                        | every schema has $schema 2020-12 and $id https://baori.ai/schema/<name>.json        |
| RL-8b38 | Every object in a schema is closed: `additionalProperties: false`, or `unevaluatedProperties: false` where it...        | Script now                                        | every object schema closes with additionalProperties or unevaluatedProperties false |
| RL-6288 | Every enum value and every step kind in the schemas appears in at least one example under...                            | Script now                                        | every enum value and step kind appears in an example                                |
| RL-ac08 | A list the contract package exports from a schema (`eventTypes`, `customEventNames`, `dataClasses`, `riskLevels`)...    | Tool: `test:packages/contract/test/check.test.ts` | four schema-equality tests exist                                                    |
| RL-8498 | A Baori event is an AG-UI `CUSTOM` event with a lowercase dotted name (`approval.requested`, `write.sent`). AG-UI...    | Script now                                        | CUSTOM event names in the schema are lowercase and dotted                           |
| RL-f43a | Within one run, `seq` starts at 1 and increases by exactly one per event.                                               | Test                                              | runtime and example tests check seq starts at 1 and increases by one                |
| RL-d1f5 | A breaking change to `plan.json` increases the plan format version (the `plan` constant). The runtime refuses a plan... | Review (warns)                                    | flag a plan.schema.json change that leaves the plan version constant unchanged      |
| RL-a74a | Compiling is deterministic: the same sources give byte-identical plan JSON, with keys in a stable order and no...       | Test                                              | a compiler test compiles twice and compares bytes                                   |

### baori/framework-surface.md

| Id      | Rule                                                                                                                     | How                         | Note                                                                                        |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------- | ------------------------------------------------------------------------------------------- |
| RL-65de | The public API of `baori` is listed in `packages/baori/api.md`; a change to what the package exports changes that...     | Script once the code exists | every name exported from packages/baori/src/index.ts appears in packages/baori/api.md       |
| RL-b113 | Every member of a Baori base class has a default, and a test proves each default, so a developer's class defines only... | Test                        | base-class tests prove each default                                                         |
| RL-c372 | `agent.yaml` can narrow a class default but never widen it; the compiler refuses a manifest that would.                  | Test                        | compiler tests prove a widening manifest is refused                                         |
| RL-3335 | Every error the framework or the guard raises is listed in its module's error catalog...                                 | Review (warns)              | flag an error message in code that no error catalog lists                                   |
| RL-abce | A message a person reads contains no stack trace, absolute path or internal id.                                          | Review (warns)              | flag user-facing messages that interpolate stacks, absolute paths or ids                    |
| RL-c3e6 | A failed step emits an event carrying the error sentence, so the run page explains a failure from the event stream...    | Test                        | runtime tests assert a failed step emits the error sentence                                 |
| RL-467e | Every log record is structured and carries `runId`, `stepId`, `operation` and `outcome` where they apply. The logger...  | Review (warns)              | flag log calls without runId or stepId; redaction proved by a logger test                   |
| RL-17d3 | A driver package is named `@baori/<module>-<driver>`, or `@<scope>/baori-<module>-<driver>` in the community, and...     | Script once the code exists | driver package.json names and baori block                                                   |
| RL-e7f2 | A driver id in code and in `agent.yaml` is the driver part of the package name: `@baori/notification-slack` is...        | Script once the code exists | driver id equals the package name suffix                                                    |
| RL-c21b | Every Baori package is ESM only, declares `exports` and `types`, has `engines.node` equal to the root's, and lists in... | Script now                  | package.json: type module, exports, types, engines.node equal to the root, files            |
| RL-036d | MUST NOT add a `preinstall`, `install` or `postinstall` script to any Baori package.                                     | Script now                  | no preinstall, install or postinstall script in any package.json                            |
| RL-91fc | A new runtime dependency in `baori` or `@baori/contract` needs a decision entry that names the alternative considered.   | Review (warns)              | flag a new dependency in baori or @baori/contract with no decision entry in the same change |

### baori/go.md

| Id      | Rule                                                                                                                     | How                                                                           | Note                                                                                                                               |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| RL-0abb | Code is formatted with `gofumpt` and `goimports`, and passes `go vet` and `golangci-lint` with `errcheck`, `govet`,...   | Tool: `golangci-lint`, `gofumpt`, `goimports`                                 |                                                                                                                                    |
| RL-ea87 | Development tools are installed outside the module. MUST NOT add a `tool` directive to `runtime/go.mod`; it adds...      | Script now                                                                    | runtime/go.mod has no tool directive                                                                                               |
| RL-ff3b | MUST NOT `panic`; return an error.                                                                                       | Tool: `golangci-lint:forbidigo`                                               |                                                                                                                                    |
| RL-7083 | `os.Exit` and `log.Fatal` appear only in `main()`, once; `main()` calls `run(args []string) error` and holds no other... | Tool: `golangci-lint:revive`                                                  | enable revive deep-exit; the main-calls-run shape stays a review point                                                             |
| RL-c817 | Wrap an error with `fmt.Errorf("...: %w", err)` and match it with `errors.Is` or `errors.As`. MUST NOT compare error...  | Tool: `golangci-lint:errorlint`                                               |                                                                                                                                    |
| RL-d3c6 | An error string is lowercase, has no trailing punctuation, does not start with "failed to" or "unable to", and does...   | Tool: `golangci-lint:revive`                                                  | revive error-strings covers case and punctuation; "failed to" and "unable to" need a small script                                  |
| RL-271f | A sentinel error is `var ErrName = errors.New(...)`; a custom error type's name ends in `Error`.                         | Tool: `golangci-lint:revive`                                                  | revive error-naming                                                                                                                |
| RL-a426 | Handle an error once: log it or return it, never both.                                                                   | Review (warns)                                                                | flag a function that logs an error and returns it                                                                                  |
| RL-48e8 | MUST NOT write `init()` functions or mutable package-level variables; pass dependencies in.                              | Tool: `golangci-lint:gochecknoinits`, `golangci-lint:gochecknoglobals`        |                                                                                                                                    |
| RL-2f91 | A function that does I/O or can block takes `context.Context` as its first parameter. MUST NOT store a context in a...   | Review (warns)                                                                | enable containedctx for the struct half; the first-parameter half is review                                                        |
| RL-8b4c | Every goroutine has an owner that can stop it and wait for it, started with `sync.WaitGroup.Go` or an equivalent...      | Review (warns)                                                                | flag a go statement with no WaitGroup or errgroup owner                                                                            |
| RL-22dd | A channel is unbuffered or has size one, unless its size is a named constant whose reason is in the module doc.          | Script now                                                                    | flag make(chan T, n) with a literal n above 1                                                                                      |
| RL-41a3 | A mutex is a named, non-pointer field, never embedded and never copied; slices and maps are copied when they cross an... | Tool: `golangci-lint:govet`                                                   | govet copylocks; embedding and boundary copies are review                                                                          |
| RL-c408 | A package name is short, lowercase and singular, never `util`, `common`, `helpers`, `shared`, `lib` or `misc`. Names...  | Script now                                                                    | package names: lowercase, singular, not util, common, helpers, shared, lib or misc; no Get prefix                                  |
| RL-05d4 | Imports are in two groups: the standard library, then the module's own packages.                                         | Tool: `goimports`                                                             |                                                                                                                                    |
| RL-2deb | Logging uses `log/slog` with structured attributes; every record inside a run carries `runId` and, inside a step,...     | Review (warns)                                                                | flag the log package and fmt.Print in runtime code                                                                                 |
| RL-095c | Every `http.Server` sets `ReadHeaderTimeout`; a streaming handler (the event stream over SSE) sets its deadlines per...  | Tool: `golangci-lint:gosec`, `golangci-lint:noctx`, `golangci-lint:bodyclose` | ResponseController for SSE is review                                                                                               |
| RL-50dc | A struct that is marshalled to JSON has a tag on every field.                                                            | Tool: `golangci-lint:musttag`                                                 |                                                                                                                                    |
| RL-c789 | A duration is a `time.Duration` and an instant is a `time.Time`; MUST NOT hold time in a bare integer.                   | Review (warns)                                                                | flag integer fields or parameters named like durations or instants                                                                 |
| RL-4a81 | Tests are table-driven with named cases, call `t.Helper()` in helpers and report `got` and `want`. MUST NOT import an... | Tool: `golangci-lint:thelper`, `golangci-lint:depguard`                       | table-driven shape and got/want are review                                                                                         |
| RL-d225 | Tests never sleep: time and concurrency are tested inside `testing/synctest`.                                            | Script now                                                                    | no time.Sleep in a _test.go file                                                                                                   |
| RL-f26f | The gate runs `go test -race ./...`.                                                                                     | Script now                                                                    | the Go test command carries -race; npm run test:go does, with `-covermode=atomic` and the floor of `scripts/go-coverage-floor.mjs` |

### baori/living-view.md

| Id      | Rule                                                                                                                     | How                         | Note                                                                                             |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------- | ------------------------------------------------------------------------------------------------ |
| RL-a6a7 | The view draws from the compiled plan and plays from the event stream, and reads nothing else. MUST NOT fetch other...   | Script once the code exists | no fetch, XMLHttpRequest or model client in packages/view/src outside the plan and event loaders |
| RL-5931 | Every plan step kind has a renderer and every event name a reducer case. An unknown kind or event shows a visible...     | Script once the code exists | every step kind and event name in the schemas has a renderer and a reducer case                  |
| RL-c96d | Every status has a word next to its icon or colour; colour is never the only signal.                                     | Review (warns)              | flag a status rendered by icon or colour with no label                                           |
| RL-0dd4 | Every interactive element is reachable by keyboard and has an accessible name.                                           | Review (warns)              | flag interactive elements without an accessible name; axe in the design-test run                 |
| RL-b3bc | Explain mode shows every step's `title` and hides technical marks; the sentence comes from the plan, never from a model. | Test                        | a view test checks explain mode shows each step title from the plan                              |

### baori/naming-grammar.md

| Id      | Rule                                                                                                                     | How                         | Note                                                                              |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------- | --------------------------------------------------------------------------------- |
| RL-36d9 | A class that extends `Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Event` or `Agent` MUST NOT end in...     | Review (warns)              | script written: naming-grammar/001-no-class-suffix.mjs, not yet registered        |
| RL-0ade | A tool, AI step or code step is named verb plus object, imperative: `LookupOrder`, `ClassifyTicket`, `IssueRefund`....   | Review (warns)              | flag tool and step class names that are not verb plus object                      |
| RL-3dd9 | An agent is named for the matter it handles, a noun: `Refund`, `Complaint`, `OrderStatus`. A sub-agent that does one...  | Review (warns)              | flag agent class names that start with a verb                                     |
| RL-972b | An approval is named for the decision being asked: `LargeRefund`, `FourEyes`. A notification or an event is named for... | Review (warns)              | flag notification and event names not in past tense                               |
| RL-6c84 | A step's key is a noun for its result: `order`, `customer`, `facts`, `risk`. Not `lookupOrderResult`, `data`, `res`.     | Review (warns)              | flag step keys like data, res or *Result                                          |
| RL-0527 | Names in `agent.yaml` are the class name in kebab-case: `lookup-order`, `classify-ticket`, `refund-issued`.              | Script once the code exists | agent.yaml names are the kebab-case class names                                   |
| RL-c6bf | Durations in a flow are written with the time verbs (`.withinDays(2)`, `.afterMinutes(5)`, `.waitAnHour()`), never as... | Script now                  | script written: naming-grammar/002-time-verbs-not-strings.mjs, not yet registered |
| RL-1104 | Modifiers are verbs on the flow line (`.tries(2)`, `.optional()`, `.when(...)`); the object form (`.retry({ tries: 2...  | Review (warns)              | flag the object form where a verb modifier exists                                 |
| RL-1e8e | A mapping is a function, never a string path. `.with((c) => ...)` is the explicit form; `'input.orderId'` as a...        | Script once the code exists | no string argument to .with() or a mapping position                               |

### baori/security-by-default.md

| Id      | Rule                                                                                                                     | How                         | Note                                                                                             |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------- | ------------------------------------------------------------------------------------------------ |
| RL-cdbf | Keys never live in code. MUST NOT commit a value that looks like a provider key or token (`sk-`, `ghp_`, `xoxb-`,...     | Script now                  | key-shaped strings (sk-, ghp_, xoxb-, AKIA, JWT, long hex or base64) anywhere in the tree        |
| RL-5359 | A write is written down. A class extending `Tool` that performs a write declares `access = 'write'`; the compiler...     | Test                        | compiler test proves a write tool without access is refused                                      |
| RL-384f | Secrets reach a tool only through the guard. Tool code MUST NOT read `process.env` for a credential and MUST NOT call... | Script once the code exists | no process.env, fetch, node:http or provider SDK in a file with a class extending Tool           |
| RL-bf60 | Fakes mode cannot reach anything. In fakes and replay mode no key is loaded, no connector is activated, only...          | Test                        | fakes-mode test fails on any live I/O                                                            |
| RL-bb0d | A write is an operation. The runtime mints and persists an operation id before dispatch; an `unknown` outcome is...      | Test                        | runtime tests for operation ids and unknown outcomes (first slice step 7)                        |
| RL-0dd2 | An approval binds the whole action. A write declared with `approval:` is refused at execute time unless its full...      | Test                        | runtime tests for the bound input digest                                                         |
| RL-03d5 | Build-time evaluation of a mapping is pure. A mapping MUST NOT read the clock, random numbers, the filesystem, the...    | Review (warns)              | flag clock, random, fs or network reads inside a mapping; the permission model enforces at build |
| RL-ecbf | Untrusted content stays untrusted. A step that reads an untrusted path produces untrusted output; declassification is... | Test                        | compiler and runtime tests carry the untrusted mark                                              |
| RL-0479 | The worker holds no private key. The guard's public CA certificate may sit in the worker; private signing keys and...    | Review (warns)              | flag private key material or provider credentials in worker code                                 |
| RL-66f3 | Driver packages are discovered from `package.json` metadata only, never by executing the package, and are installed...   | Review (warns)              | flag driver discovery that imports or runs a package                                             |

### baori/testing.md

| Id      | Rule                                                                                                                    | How             | Note                                                                                              |
| ------- | ----------------------------------------------------------------------------------------------------------------------- | --------------- | ------------------------------------------------------------------------------------------------- |
| RL-0b2d | Coverage is at least 95% for lines, branches and functions in every package. TypeScript runs `node --test...            | Script now      | every package test command carries the 95% thresholds; only @baori/contract does today            |
| RL-eff2 | TypeScript tests use `node:test` and `node:assert/strict`; Go tests use `testing`. MUST NOT add a third-party test...   | Script now      | no vitest, jest, mocha, chai, sinon or testify in any manifest                                    |
| RL-8fca | A TypeScript test lives in its package's `test/` directory as `<subject>.test.ts`; a Go test lives next to its code...  | Script now      | TS tests in <package>/test/*.test.ts, Go tests next to code; examples/acme-shop uses tests/ today |
| RL-1095 | A test's name is a sentence about behaviour (`refuses a write without access`). MUST NOT start it with "should" or...   | Script now      | test names do not start with "should" or "test"                                                   |
| RL-253a | One behaviour per test.                                                                                                 | Review (warns)  | flag a test with assertions on unrelated subjects                                                 |
| RL-fc32 | MUST NOT commit `.only`, `.skip`, `todo` or `t.Skip`.                                                                   | Script now      | no .only, .skip, todo or t.Skip                                                                   |
| RL-b815 | Mock only at a boundary: the store, a notifier, a connector, a model adapter, the clock. MUST NOT mock a module of...   | Review (warns)  | flag a mock of a module inside the package under test                                             |
| RL-7fa3 | Time is faked: `mock.timers` in `node:test`, `testing/synctest` in Go. MUST NOT sleep in a test.                        | Script now      | no setTimeout or timers/promises sleep in a test file that does not enable mock.timers            |
| RL-6f9d | Snapshots are used only for a compiled plan and an event stream, stored as readable JSON.                               | Review (warns)  | flag snapshot files that are not a plan or an event stream                                        |
| RL-2dc2 | Fixtures are synthetic and short, never copied from real customer data.                                                 | Review (warns)  | flag real-looking emails, phone numbers and IBANs in fixtures                                     |
| RL-dd28 | A fake system behaves like the real one for every case the tests use and records every call it receives, so a test...   | Read and follow | fidelity of a fake is judged against the real system                                              |
| RL-ab82 | Once Acme Shop runs, the milestone is an end-to-end test in the gate: `npm run dev`, play the 140 EUR refund with no... | Parked          | applies once Acme Shop runs; then an end-to-end test in the gate                                  |
| RL-a5f1 | The hot paths (compiling a plan, reducing the event stream, the guard's proxy) each have a benchmark, and a...          | Parked          | applies once the compiler, reducer and proxy exist; then a benchmark gate                         |

### baori/typescript.md

| Id      | Rule                                                                                                                     | How                                                                                                                                                                               | Note                                                                                                                 |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| RL-1fea | `tsconfig.base.json` turns on `strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`,...                     | Script now                                                                                                                                                                        | tsconfig.base.json flags on; no workspace tsconfig turns one off                                                     |
| RL-ae09 | MUST NOT use `any`. Use `unknown` and narrow it.                                                                         | Tool: `eslint:@typescript-eslint/no-explicit-any`                                                                                                                                 |                                                                                                                      |
| RL-51f7 | MUST NOT use `@ts-ignore`. `@ts-expect-error` carries its reason on the same line.                                       | Tool: `eslint:@typescript-eslint/ban-ts-comment`                                                                                                                                  |                                                                                                                      |
| RL-a240 | Type assertions (`as X`) and non-null assertions (`!`) are allowed only in tests and where a value cannot be...          | Review (warns)                                                                                                                                                                    | flag `as X` outside tests; eslint no-non-null-assertion also fires in tests, so add a test override                  |
| RL-c244 | Named exports only. The one exception is an agent's entry file, `agents/<name>/agent.ts`, which default-exports its...   | Script now                                                                                                                                                                        | no default export except agents/<name>/agent.ts                                                                      |
| RL-f18c | Use `import type` for type-only imports and `export type` for type-only re-exports.                                      | Tool: `eslint:@typescript-eslint/consistent-type-imports`, `eslint:@typescript-eslint/consistent-type-exports`                                                                    |                                                                                                                      |
| RL-b7b2 | MUST NOT use `require`, `namespace`, `enum` or `/// <reference>`. A fixed set of values is an `as const` array and...    | Tool: `eslint:@typescript-eslint/no-require-imports`, `eslint:@typescript-eslint/no-namespace`, `eslint:@typescript-eslint/triple-slash-reference`, `eslint:no-restricted-syntax` |                                                                                                                      |
| RL-0862 | Node built-ins are imported with the `node:` prefix (`node:fs`), and relative imports end in `.js`, as `NodeNext`...     | Script now                                                                                                                                                                        | node: prefix on built-ins; tsc NodeNext already refuses a relative import without .js                                |
| RL-f52e | `const` by default, `let` only when the value is reassigned, never `var`.                                                | Tool: `eslint:prefer-const`, `eslint:no-var`                                                                                                                                      |                                                                                                                      |
| RL-428b | Compare with `===` and `!==`; `== null` is the only loose comparison allowed.                                            | Tool: `eslint:eqeqeq`                                                                                                                                                             |                                                                                                                      |
| RL-54d1 | A `switch` on a union is exhaustive, ending in a `default` that assigns the value to `never`.                            | Tool: `eslint:@typescript-eslint/switch-exhaustiveness-check`                                                                                                                     |                                                                                                                      |
| RL-73d0 | Every promise is awaited, returned or explicitly voided.                                                                 | Tool: `eslint:@typescript-eslint/no-floating-promises`, `eslint:@typescript-eslint/no-misused-promises`                                                                           |                                                                                                                      |
| RL-6e3b | A condition is a boolean. MUST NOT rely on the truthiness of a string, a number or an object.                            | Tool: `eslint:@typescript-eslint/strict-boolean-expressions`                                                                                                                      |                                                                                                                      |
| RL-8a72 | Throw only `Error` instances; compiler and dev-command code throws `BuildError`. A `catch` rethrows, converts to a...    | Tool: `eslint:@typescript-eslint/only-throw-error`, `eslint:no-empty`                                                                                                             | the BuildError half is RL-6d9c                                                                                       |
| RL-4c46 | A class field that is never reassigned is `readonly`. MUST NOT write the `public` keyword or use `#private` fields.      | Tool: `eslint:@typescript-eslint/prefer-readonly`, `eslint:@typescript-eslint/explicit-member-accessibility`, `eslint:no-restricted-syntax`                                       |                                                                                                                      |
| RL-50fe | An object shape is an `interface`; a union or mapped type is a `type`.                                                   | Tool: `eslint:@typescript-eslint/consistent-type-definitions`                                                                                                                     |                                                                                                                      |
| RL-0ea3 | An exported function declares its return type.                                                                           | Tool: `eslint:@typescript-eslint/explicit-module-boundary-types`                                                                                                                  |                                                                                                                      |
| RL-7e6e | Imports are grouped as Node built-ins, external packages, Baori packages, then relative, with no unused import.          | Script now                                                                                                                                                                        | import groups in order; unused imports are already caught by @typescript-eslint/no-unused-vars                       |
| RL-3cdf | Library code under `packages/*/src` MUST NOT call `console.*`; only the CLI's output layer writes to the terminal.       | Tool: `eslint:no-console`                                                                                                                                                         |                                                                                                                      |
| RL-030b | `process.env` is read in one config module per package and nowhere else.                                                 | Script now                                                                                                                                                                        | process.env read in one config module per package                                                                    |
| RL-d536 | Identifiers use ASCII letters and digits, no leading or trailing `_`, no `I` prefix on interfaces, and acronyms as...    | Script now                                                                                                                                                                        | or configure @typescript-eslint/naming-convention: no I prefix, no leading or trailing underscore, acronyms as words |
| RL-3cb3 | A single-letter name is allowed only for a short-lived local; `c` is the flow context in a mapping or condition (`(c)... | Review (warns)                                                                                                                                                                    | flag single-letter names outside short callbacks; c is allowed                                                       |
| RL-32b5 | One ESLint config at the root (`eslint.config.js`, `typescript-eslint` `strict-type-checked` and...                      | Script now                                                                                                                                                                        | no eslint or prettier config below the root; root Prettier values as stated                                          |
| RL-00a0 | The formatter owns the layout. MUST NOT hand-format code against it.                                                     | Tool: `prettier`                                                                                                                                                                  |                                                                                                                      |
| RL-6298 | `eslint-disable` names the rule and gives a reason after `--`, on the next line only, and a file holds at most one.      | Script now                                                                                                                                                                        | eslint-disable names a rule, has -- reason, next line only, at most one per file                                     |
| RL-b3e2 | `knip` reports zero unused files, exports, types and dependencies.                                                       | Tool: `knip`                                                                                                                                                                      |                                                                                                                      |
| RL-b084 | `npm run typecheck` (`tsc -b` across the workspace) passes before work is called done.                                   | Tool: `tsc -b`                                                                                                                                                                    |                                                                                                                      |

### baori/writing.md

| Id      | Rule                                                                                                                    | How                         | Note                                                                               |
| ------- | ----------------------------------------------------------------------------------------------------------------------- | --------------------------- | ---------------------------------------------------------------------------------- |
| RL-8b44 | No issue or pull request number in code, tests or docs.                                                                 | Script now                  | no issue or PR number in code, tests or docs                                       |
| RL-bd6f | Every package has a `README.md` with how to install it, one example and a link to its docs.                             | Script now                  | every package has a README.md with install, an example and a docs link             |
| RL-4cf0 | A decision is one dated entry in `docs/decisions-during-build.md`, with the status accepted, superseded or rejected.... | Review (warns)              | flag an edited (not appended) entry in docs/decisions-during-build.md              |
| RL-323a | Four filler words are banned in docs, guides and messages.                                                              | Script now                  | banned filler words in docs, guides and messages; rule files exempt                |
| RL-8186 | Two claim words are banned in public wording; say "evidence for your controls".                                         | Review (warns)              | flag the two banned claim words in public wording; negations and rule files exempt |
| RL-62b0 | A claim in public wording (a speed, a guarantee, "exactly one effect") is made only once the test that proves it...     | Read and follow             | whether a claim is proved is judged against the named test                         |
| RL-5a29 | Every TypeScript example in a package README or guide compiles against the current packages, checked in the gate.       | Script once the code exists | a gate test type-checks every TypeScript block in package READMEs and guides       |

### coding/analytics-instrumentation.md

| Id      | Rule                                                                                          | How    | Note                                                                             |
| ------- | --------------------------------------------------------------------------------------------- | ------ | -------------------------------------------------------------------------------- |
| RL-331d | Instrument every feature. When you build a user-facing behavior, add the analytics event(s)   | Parked | Baori ships no product analytics; telemetry is OpenTelemetry under its own rules |
| RL-239a | One convention, 100% consistent. Follow the naming convention already observed in the         | Parked | Baori ships no product analytics                                                 |
| RL-37ee | No variable data in event names. Names are stable identifiers; dynamic values are properties. | Parked | Baori ships no product analytics                                                 |
| RL-43e8 | Document each event. Every event has one per-event doc at                                     | Parked | Baori ships no product analytics                                                 |
| RL-e311 | Govern every new event. A brand-new event is a decision, not a silent addition: it must go    | Parked | Baori ships no product analytics                                                 |
| RL-bb96 | Never invent PII capture silently. If an event or property would carry personal data, flag it | Parked | Baori ships no product analytics                                                 |

### coding/architecture.md

| Id      | Rule                                                                                                               | How             | Note                                                                                   |
| ------- | ------------------------------------------------------------------------------------------------------------------ | --------------- | -------------------------------------------------------------------------------------- |
| RL-08a6 | Module ownership and boundaries are defined per-project in `docs/instructions/rules/module-map.yml`. Consult it... | Read and follow | module ownership is read from module-map.yml during planning                           |
| RL-42c0 | Extend an existing module before creating a new one; add a new module only when no existing boundary fits.         | Read and follow | a design judgement                                                                     |
| RL-0b99 | Expose cross-module dependencies through public interfaces; do not reach into another module's internals.          | Review (warns)  | flag a relative import that leaves its package, or an import of another package's src/ |
| RL-9b9a | Record significant architectural decisions in `docs/`.                                                             | Same as RL-4cf0 |                                                                                        |

### coding/code-quality.md

| Id      | Rule                                                                                                                     | How                                                                              | Note                                                            |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------- | --------------------------------------------------------------- |
| RL-bf3f | Match the surrounding code's style, naming, and structure; read neighboring files before adding new ones.                | Read and follow                                                                  | matching surrounding style is judgement; tools enforce the rest |
| RL-46d7 | Keep functions small and single-purpose; avoid abstractions not required by the current change.                          | Same as RL-786d                                                                  |                                                                 |
| RL-f953 | Handle errors explicitly and propagate them with context; no silent catches.                                             | Same as RL-8a72                                                                  |                                                                 |
| RL-564a | Do not leave dead code, commented-out blocks, or unused imports you introduced.                                          | Tool: `knip`, `eslint:@typescript-eslint/no-unused-vars`, `golangci-lint:unused` | commented-out code is RL-7b98                                   |
| RL-04a1 | Resolve any shared value (filesystem paths, runtime/package roots, config, clients) through the one canonical helper.... | Review (warns)                                                                   | flag a re-derived path or root where a shared helper exists     |
| RL-3697 | Avoid silent last-resort fallbacks (returning a guessed default when resolution fails, or treating an empty result as... | Review (warns)                                                                   | flag a catch or empty result that returns a default             |

### coding/code-review.md

| Id      | Rule                                                                                                            | How                  | Note |
| ------- | --------------------------------------------------------------------------------------------------------------- | -------------------- | ---- |
| RL-b71c | Prioritize correctness, regressions, and verification gaps over style nits.                                     | Tool: `paqad:review` |      |
| RL-66f6 | Call out rollback and data-integrity risk explicitly.                                                           | Tool: `paqad:review` |      |
| RL-73cb | Treat missing, skipped, or weakened tests as blocking findings.                                                 | Tool: `paqad:review` |      |
| RL-3b88 | Confirm the change does only what the request asked; flag scope creep and unrelated edits.                      | Tool: `paqad:review` |      |
| RL-8ea0 | Block any locally re-derived value that a shared helper already resolves (paths, roots, config); require the... | Tool: `paqad:review` |      |

### coding/codebase-health.md

10 steps of the paqad codebase-health workflow. The workflow enforces them; they are not code rules and get no scripts: RL-f2f8, RL-4c78, RL-5785, RL-cb61, RL-2b7d, RL-e398, RL-1af8, RL-6e45, RL-7664, RL-692c.

### coding/design-retest.md

21 steps of the paqad design-retest workflow. The workflow enforces them; they are not code rules and get no scripts: RL-2306, RL-0199, RL-94d2, RL-1c53, RL-ff75, RL-a5b2, RL-245a, RL-dede, RL-e89e, RL-a877, RL-a002, RL-7849, RL-3b0f, RL-e86a, RL-0aa2, RL-e2ef, RL-74ea, RL-2ece, RL-9be7, RL-27d2, RL-ea01.

### coding/design-test.md

54 steps of the paqad design-test workflow. The workflow enforces them; they are not code rules and get no scripts: RL-35ce, RL-4fd3, RL-5d67, RL-76bd, RL-ecfe, RL-6bcf, RL-3d12b, RL-e872, RL-6b2c, RL-bf14, RL-b19e, RL-4980, RL-976e, RL-1c1d, RL-b09e, RL-61b3, RL-5795, RL-9292, RL-8d84, RL-c1c2, RL-7713, RL-08b6, RL-77ab, RL-24fa, RL-02a5, RL-bbcc, RL-5b4d, RL-5d56, RL-bb26, RL-0678, RL-20a0, RL-a1d2, RL-eb3c, RL-5e21, RL-d6cd, RL-6e87, RL-3069, RL-e5c8, RL-6559, RL-32bb, RL-8c37, RL-e0c0, RL-27c5, RL-d1f57, RL-24f3, RL-08a1, RL-70ea, RL-da85, RL-06c9, RL-eaec, RL-e17d, RL-f2f2, RL-c0dd, RL-b216.

### coding/feature-development.md

52 steps of the paqad feature-development workflow. The workflow enforces them; they are not code rules and get no scripts: RL-7c89, RL-7a94, RL-50f4, RL-113d, RL-0cb1, RL-3caf, RL-c992, RL-65d6, RL-04cc, RL-a3a4, RL-e055, RL-d8ea, RL-f91e, RL-c799, RL-264a, RL-92c9, RL-496d, RL-33a4, RL-1091, RL-48b3, RL-876f, RL-2f27, RL-fab8, RL-765e, RL-4a5e, RL-639d, RL-408c, RL-e575, RL-0ca2, RL-ddaf, RL-c174, RL-e1aa, RL-f03e, RL-2e65, RL-db0c, RL-c6e6, RL-3e38, RL-66ed, RL-e522, RL-e216, RL-8a2d, RL-18bd, RL-2fb4, RL-4789, RL-0b14, RL-66ed4, RL-ede8, RL-f1af, RL-2a31, RL-e8aa, RL-2684, RL-791a.

### coding/health-retest.md

5 steps of the paqad health-retest workflow. The workflow enforces them; they are not code rules and get no scripts: RL-2daa, RL-ec30, RL-475c, RL-38db, RL-d9a7.

### coding/site-map-retest.md

4 steps of the paqad site-map-retest workflow. The workflow enforces them; they are not code rules and get no scripts: RL-ab80, RL-e07d, RL-a1b2, RL-b580.

### coding/site-map.md

10 steps of the paqad site-map workflow. The workflow enforces them; they are not code rules and get no scripts: RL-24ab, RL-a9e4, RL-8e09, RL-eac6, RL-df04, RL-3d1e, RL-3d2f, RL-d19d, RL-2601, RL-ec6f.

### coding/stacks/_shared/api-design.md

| Id      | Rule                                                                                                                     | How             | Note                                                                                   |
| ------- | ------------------------------------------------------------------------------------------------------------------------ | --------------- | -------------------------------------------------------------------------------------- |
| RL-8b30 | Prefer additive, backward-compatible changes; deprecate before removing a field or endpoint, and version when a break... | Same as RL-d1f5 | the plan format version                                                                |
| RL-d041 | Validate every request payload at the boundary and reject unknown fields where the contract is closed.                   | Same as RL-8b38 |                                                                                        |
| RL-72a8 | Document request shape, response shape, status codes, and error format together for each endpoint.                       | Parked          | no HTTP API documented yet; applies to the guard's HTTP and SSE endpoints when written |
| RL-04c4 | Keep resource naming, pagination, and error envelopes consistent across endpoints.                                       | Parked          | no HTTP API yet                                                                        |

### coding/stacks/_shared/ci-cd.md

| Id      | Rule                                                                                                  | How                       | Note                                                           |
| ------- | ----------------------------------------------------------------------------------------------------- | ------------------------- | -------------------------------------------------------------- |
| RL-c5f0 | CI must run the same format, lint, test, and build gates that block local delivery.                   | Parked                    | no CI workflows yet; see docs/repository-setup.md              |
| RL-c17c | Keep the pipeline green; do not merge on red.                                                         | Parked                    | no CI yet                                                      |
| RL-3d8c | Commit the lockfile and pin tool versions so CI and local environments resolve the same dependencies. | Script now                | package-lock.json committed; no other lockfile                 |
| RL-a9d3 | Fail the build on high or critical dependency advisories.                                             | Tool: `npm run vulncheck` | osv-scanner and govulncheck; not run in a gate until CI exists |

### coding/stacks/_shared/environment.md

| Id      | Rule                                                                                                                   | How             | Note                                                                       |
| ------- | ---------------------------------------------------------------------------------------------------------------------- | --------------- | -------------------------------------------------------------------------- |
| RL-7268 | Resolve configuration through a single typed and validated layer, not scattered raw environment reads across the code. | Same as RL-030b |                                                                            |
| RL-12e4 | Fail fast at startup when a required variable is missing, with a message naming what's absent.                         | Review (warns)  | flag a config module that reads a required variable without a named error  |
| RL-54f2 | Commit a `.env.example` documenting every variable; never commit real secrets.                                         | Parked          | no environment variables are read yet; add .env.example with the first one |
| RL-549b | Default to safe local-development values, never production values.                                                     | Read and follow | a design judgement                                                         |

### coding/stacks/_shared/git.md

| Id      | Rule                                                                                   | How                      | Note                                                       |
| ------- | -------------------------------------------------------------------------------------- | ------------------------ | ---------------------------------------------------------- |
| RL-c1df | Commit one coherent change at a time, with a message that explains why, not only what. | Tool: `paqad:commit-msg` | the commit template in .paqad/configs/git-workflow         |
| RL-6fcb | Do not rewrite or force-push published history without explicit instruction.           | Read and follow          | agent conduct                                              |
| RL-ea76 | Keep build artifacts, dependencies, and secrets out of commits via `.gitignore`.       | Script now               | .gitignore covers node_modules, dist, runtime/bin and .env |

### coding/stacks/node-library/conventions.md

| Id       | Rule                                                                                                                     | How                                                                       | Note                                                                                                                    |
| -------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| RL-91d1  | Export everything intentionally via `src/index.ts` (or `src/index.js`). Do not rely on consumers importing internal...   | Same as RL-c21b                                                           |                                                                                                                         |
| RL-89bf  | Use explicit named exports. Avoid default exports for libraries: they are harder to tree-shake and rename consistently.  | Same as RL-c244                                                           |                                                                                                                         |
| RL-59fa  | Group exports logically using barrel files (`src/utils/index.ts`, `src/types/index.ts`), but do not create barrel...     | Review (warns)                                                            | flag barrel files that re-export whole sub-trees                                                                        |
| RL-72cb  | Mark the `exports` field in `package.json` with conditional exports for CJS/ESM dual-build when needed.                  | Superseded by RL-c21b (ESM only)                                          |                                                                                                                         |
| RL-f7db  | Ship declaration files (`.d.ts`) alongside compiled output: never rely on consumers having `ts-node` at runtime.         | Tool: `tsconfig:declaration`                                              |                                                                                                                         |
| RL-58f9  | Use `types` (or `typings`) field in `package.json` to point to the primary `.d.ts` entry.                                | Same as RL-c21b                                                           |                                                                                                                         |
| RL-f684  | Avoid exporting internal implementation types through the public API. Use `@internal` JSDoc tags on types that must...   | Review (warns)                                                            | flag exported types from internal paths                                                                                 |
| RL-ae8e  | When using `tsup`, `rollup`, or `unbuild`, verify the output includes correct source maps and declaration maps.          | Parked                                                                    | the build uses tsc, not tsup, rollup or unbuild                                                                         |
| RL-3029  | Removing or renaming exported functions, classes, or types                                                               | Parked                                                                    | nothing is published; applies from the first release, through api.md (RL-65de)                                          |
| RL-08e6  | Adding required parameters to public functions                                                                           | Parked                                                                    | nothing is published; applies from the first release                                                                    |
| RL-0056  | Changing the return type of a public function                                                                            | Parked                                                                    | nothing is published; applies from the first release                                                                    |
| RL-886e  | Removing fields from public interfaces or types                                                                          | Parked                                                                    | nothing is published; applies from the first release                                                                    |
| RL-d9c5  | Changing a synchronous API to async (or vice versa)                                                                      | Parked                                                                    | nothing is published; applies from the first release                                                                    |
| RL-2fd8  | Declare framework/runtime packages as `peerDependencies`, not `dependencies`, to avoid duplication in consumer projects. | Review (warns)                                                            | flag a framework package such as zod listed as a dependency of baori                                                    |
| RL-e536  | Always declare a `peerDependenciesMeta` entry marking peer deps as optional when the library works without them.         | Script now                                                                | every peer dependency has a peerDependenciesMeta optional entry                                                         |
| RL-dc05  | Test against the full range of declared peer dependency versions in CI.                                                  | Parked                                                                    | no CI yet                                                                                                               |
| RL-98fd  | Set `"sideEffects": false` in `package.json` if the library has no side effects at module evaluation time.               | Script now                                                                | every package declares sideEffects false; none does today                                                               |
| RL-8ad0  | Avoid top-level `console.log`, `require()` calls, or global mutations in the module scope.                               | Tool: `eslint:no-console`, `eslint:@typescript-eslint/no-require-imports` |                                                                                                                         |
| RL-aa9a  | Publish ESM output (`"type": "module"` or `.mjs` files) to enable static analysis by bundlers.                           | Same as RL-c21b                                                           |                                                                                                                         |
| RL-f370  | Do not use `require()` or `import()` with dynamic, user-controlled paths in library code.                                | Review (warns)                                                            | flag import() or require with a non-literal path                                                                        |
| RL-4056  | Track bundle size in CI using `bundlesize`, `size-limit`, or equivalent.                                                 | Parked                                                                    | applies to the view bundle once it exists                                                                               |
| RL-42a6  | Avoid bundling large dependencies: prefer marking them as `peerDependencies` or `optionalDependencies`.                  | Same as RL-91fc                                                           |                                                                                                                         |
| RL-36974 | Audit the published package contents using `npm pack --dry-run` and configure the `files` field in `package.json` to...  | Same as RL-c21b                                                           | the files field                                                                                                         |
| RL-304d  | Maintain a `CHANGELOG.md` in the standard Keep a Changelog format.                                                       | Parked                                                                    | nothing is published; changelogs start with the first release                                                           |
| RL-99f5  | Every PR that changes public behaviour must include a changeset entry.                                                   | Parked                                                                    | changesets are not set up; see docs/repository-setup.md                                                                 |
| RL-13dc  | Automate releases from the main branch using CI to prevent manual version-bumping errors.                                | Parked                                                                    | nothing is released yet                                                                                                 |
| RL-d41a  | Tag releases in git before publishing to npm.                                                                            | Parked                                                                    | nothing is released yet                                                                                                 |
| RL-e8a6  | Write unit tests for every public function and class, testing the public contract, not the implementation.               | Same as RL-0b2d                                                           |                                                                                                                         |
| RL-bc6c  | Test edge cases at API boundaries: `null`, `undefined`, empty arrays, empty strings, very large inputs.                  | Same as RL-0b2d                                                           | branch coverage                                                                                                         |
| RL-853f  | Never test private methods directly: refactor if the private implementation needs its own test coverage.                 | Same as RL-83fd                                                           |                                                                                                                         |
| RL-e767  | Test complex interactions between public APIs (e.g., composing multiple exported utilities).                             | Read and follow                                                           | a judgement about test design                                                                                           |
| RL-b517  | If the library wraps I/O (file system, network, database), write integration tests against the real system, not mocks.   | Superseded by RL-b815 and RL-bf60 (decision D-01M6GNW12JWWX9GAE296VM7CKX) |                                                                                                                         |
| RL-10bb  | Validate all arguments on every exported function and method. Do not trust the caller.                                   | Review (warns)                                                            | flag exported functions that take unknown input without a schema check                                                  |
| RL-a47d  | Throw descriptive `TypeError` or `RangeError` for invalid input rather than returning `undefined` silently.              | Review (warns)                                                            | scoped by decision D-01M6GNW1C8D35P0G13YKFHHGJ5: BuildError in compiler and dev code, TypeError or RangeError elsewhere |
| RL-6822  | Sanitize string inputs that will be used in file paths, URLs, or shell commands.                                         | Review (warns)                                                            | flag string input reaching a path, URL or shell call                                                                    |
| RL-a8ca  | Never write to `obj[key]` where `key` comes from untrusted input without checking `key !== '__proto__'`, `key !==...     | Review (warns)                                                            | flag obj[key] writes with a non-literal key                                                                             |
| RL-7b3d  | Use `Object.create(null)` for internal maps that store user-supplied keys.                                               | Review (warns)                                                            | flag {} used as a map of user keys                                                                                      |
| RL-25ac  | Prefer `Map` and `Set` over plain objects for dynamic key storage.                                                       | Review (warns)                                                            | flag objects used as dynamic dictionaries                                                                               |
| RL-2940  | Never use `eval()` or the `Function()` constructor with dynamic strings.                                                 | Tool: `eslint:@typescript-eslint/no-implied-eval`                         | add eslint no-eval and no-new-func, which are not on today                                                              |
| RL-8b6c  | Never use `child_process.exec()` with user-supplied input: use `execFile()` with argument arrays.                        | Review (warns)                                                            | flag child_process exec                                                                                                 |
| RL-d8b7  | Never deserialize untrusted data with `JSON.parse()` without schema validation.                                          | Review (warns)                                                            | flag JSON.parse results used without a schema check                                                                     |
| RL-50f6  | Commit your lockfile (`pnpm-lock.yaml` or `package-lock.json`).                                                          | Same as RL-3d8c                                                           |                                                                                                                         |
| RL-a921  | Run `pnpm audit` in CI and fail on high/critical advisories.                                                             | Superseded by npm run vulncheck (npm workspaces, not pnpm)                |                                                                                                                         |
| RL-61d4  | Minimize the dependency tree: prefer zero-dependency implementations for simple utilities.                               | Same as RL-91fc                                                           |                                                                                                                         |
| RL-397b  | Review all transitive dependencies before publishing a new major version.                                                | Parked                                                                    | nothing is published yet                                                                                                |

### content/attribution.md

| Id      | Rule                                                                                  | How             | Note                                    |
| ------- | ------------------------------------------------------------------------------------- | --------------- | --------------------------------------- |
| RL-b022 | Attribute externally-derived facts, metrics, and claims whenever the source is known. | Read and follow | editorial judgement for written content |
| RL-deee | Distinguish observed facts from recommendations and inference.                        | Read and follow | editorial judgement for written content |
| RL-7134 | Do not present guessed numbers or unsupported product claims as verified.             | Read and follow | editorial judgement for written content |

### content/code-snippets.md

| Id      | Rule                                                                                        | How             | Note                                    |
| ------- | ------------------------------------------------------------------------------------------- | --------------- | --------------------------------------- |
| RL-259d | Include code only when it helps explain the content.                                        | Read and follow | editorial judgement for written content |
| RL-1cfc | Keep snippets short and anchored to the reader task.                                        | Read and follow | editorial judgement for written content |
| RL-de84 | Prefer paraphrase plus a focused snippet over long pasted code blocks.                      | Read and follow | editorial judgement for written content |
| RL-4409 | When coding context is active, align code examples with the detected stack and conventions. | Read and follow | editorial judgement for written content |

### content/markdown.md

| Id      | Rule                                                      | How             | Note                                    |
| ------- | --------------------------------------------------------- | --------------- | --------------------------------------- |
| RL-4826 | Use headings that reflect the reader task.                | Read and follow | editorial judgement for written content |
| RL-5efa | Keep paragraphs short and lists flat.                     | Read and follow | editorial judgement for written content |
| RL-0404 | Use tables only when they improve comparison clarity.     | Read and follow | editorial judgement for written content |
| RL-3501 | Avoid filler introductions and repetitive recap sections. | Read and follow | editorial judgement for written content |

### content/writing.md

| Id      | Rule                                                                                               | How             | Note                                    |
| ------- | -------------------------------------------------------------------------------------------------- | --------------- | --------------------------------------- |
| RL-2266 | Lead with the user outcome, not internal process notes.                                            | Read and follow | editorial judgement for written content |
| RL-31b9 | Prefer short sections, scannable headings, and explicit next actions.                              | Read and follow | editorial judgement for written content |
| RL-20e4 | Keep tone consistent with the project or provided style guide.                                     | Read and follow | editorial judgement for written content |
| RL-1192 | Convert vague asks into a concrete structure before drafting.                                      | Read and follow | editorial judgement for written content |
| RL-c3ba | If the project also has coding active, pull technical context from the stack and keep it accurate. | Read and follow | editorial judgement for written content |

### security/pentest.md

38 steps of the paqad pentest workflow. The workflow enforces them; they are not code rules and get no scripts: RL-4e97, RL-96c8, RL-0f89, RL-4563, RL-0f94, RL-fda1, RL-e88e, RL-df95, RL-a16f, RL-c4bf, RL-464a, RL-8ec6, RL-7b89, RL-2c52, RL-5a42, RL-3b87, RL-1024, RL-0488, RL-a5d4, RL-0277, RL-1bf4, RL-b041, RL-5fa0, RL-efbb, RL-22e2, RL-80eb, RL-bafb, RL-227d, RL-6484, RL-9fcf, RL-cec7, RL-42b0, RL-2cf0, RL-0499, RL-7671, RL-f201, RL-e744, RL-8060.

## Sources

- `docs/requirements.md`, `docs/rules-review.md`, `docs/rules-as-scripts.md`, `docs/instructions/stack/README.md`, and the configs: `eslint.config.js`, `tsconfig.base.json`, `.prettierrc.json`, `knip.json`, `.jscpd.json`, `runtime/.golangci.yml`, the package manifests.
- Harness engineering practice, deterministic checks with messages that state the fix: [Augment Code, harness engineering for AI coding agents](https://augmentcode.com/guides/harness-engineering-ai-coding-agents), [custom linters for AI agent guidance](https://cdn.jsdelivr.net/npm/harness-copilot@0.1.2/templates/linters/README.md).
