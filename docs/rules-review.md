# Rules review: the proposed list against the project (3 Nov 2026)

An outside LLM proposed 246 rules ("Baori rules: the plain list"). Each was checked against the repository as it is (npm workspaces, ESM, `node:test`, no semicolons, Go standard library only, no UI library chosen), against `docs/requirements.md`, against Baori's own rules and against what Paqad already does: its shared rule packs and its feature-development workflow (plan, spec, rules load, build, review, checks, docs sync, delivery). A rule that a Paqad stage or an existing rule already enforces was not added again.

Owner decisions taken on 3 Nov 2026: no comments inside code, doc comments allowed above declarations; coverage at 95% for lines, branches and functions; ESLint with `typescript-eslint` plus Prettier; repository and CI setup kept out of the rules, in `docs/repository-setup.md`.

## Outcome

| Verdict | Count | Meaning                                                         |
| ------- | ----- | --------------------------------------------------------------- |
| Kept    | 80    | Added as proposed, or with wording tightened                    |
| Changed | 36    | Added, but corrected to fit the project                         |
| Covered | 79    | Already enforced by a Baori rule, a Paqad pack or a Paqad stage |
| Dropped | 20    | Wrong for this project, or noise                                |
| Setup   | 31    | Not a code rule; moved to `docs/repository-setup.md`            |

Plus 14 rules not in the list, found by research or by reading the requirements (last section).

## Where the rules went

All new rules are in `docs/instructions/rules/baori/`: `code-shape.md`, `typescript.md`, `go.md`, `testing.md`, `contract.md`, `framework-surface.md`, `living-view.md`, `writing.md`, and two additions to `constitution.md`.

## Verdict per proposed rule

### 1. Constitution (1 to 15)

| #      | Verdict | Why                                                                                                                                              |
| ------ | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1      | Covered | RL-b2e3, shared RL-b228; Paqad's development stage and review (RL-3b88)                                                                          |
| 2      | Covered | Shared RL-787a; Paqad planning loads module docs, the docs-sync stage writes them back                                                           |
| 3      | Covered | RL-ad8f, shared RL-3143, Paqad checks                                                                                                            |
| 4      | Covered | Shared RL-a754 and RL-363b, Paqad's checks stage                                                                                                 |
| 5      | Covered | Shared RL-6352 and Paqad's decision pause                                                                                                        |
| 6      | Covered | Shared RL-7017                                                                                                                                   |
| 7      | Covered | RL-8808. The proposal's "except the one AI step runtime" was wrong: model calls live in the Go guard                                             |
| 8      | Changed | Became `api.md` in framework-surface. The proposed export allowlist missed `baori/testing` fakes, `step()`, `HandOver` and types like `In<this>` |
| 9      | Covered | RL-6887, made checkable in living-view                                                                                                           |
| 10     | Covered | RL-b6bf                                                                                                                                          |
| 11     | Covered | RL-6d9c. The path `packages/baori/src/compile/**` was invented                                                                                   |
| 12     | Covered | RL-a00e                                                                                                                                          |
| 13     | Covered | RL-3a5b, with a script                                                                                                                           |
| 14, 15 | Covered | `coding/code-quality.md` and `coding/code-review.md` (RL-8ea0)                                                                                   |

### 2. Files and size (16 to 31)

| #                | Verdict | Why                                                                                                                                      |
| ---------------- | ------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| 16 to 26, 28, 30 | Kept    | code-shape. Rule 23 also took the boolean-parameter rule (55)                                                                            |
| 27               | Dropped | `@baori/contract`'s `index.ts` holds the validators by design; the node-library pack already says to export through `index.ts` (RL-91d1) |
| 29               | Changed | File naming kept; "`*.test.ts` next to the file" is wrong here, tests live in each package's `test/`                                     |
| 31               | Setup   | A GitHub ruleset setting                                                                                                                 |

### 3. TypeScript language (32 to 58)

| #                                                              | Verdict | Why                                                                                                                                             |
| -------------------------------------------------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| 32, 33, 34, 37, 38, 39, 40, 42, 44, 46, 47, 50, 51, 55, 56, 57 | Kept    | typescript (55 in code-shape). `tsconfig.base.json` lacks four of rule 32's flags today (tech debt)                                             |
| 35                                                             | Changed | The "one-line reason" comment conflicts with no comments; allowed where a value cannot be narrowed                                              |
| 36                                                             | Changed | Agents are `export default class Refund extends Agent` (requirements 5.2), so the agent entry file is the one exception                         |
| 41                                                             | Changed | Exhaustiveness through a `never` default                                                                                                        |
| 43                                                             | Dropped | `func-style` is churn; `this` is the fluent flow builder by design                                                                              |
| 45                                                             | Changed | "Explained by a comment on the catch line" removed; `BuildError` added                                                                          |
| 48                                                             | Covered | Map and Set: node-library RL-25ac; `array-type` is formatter-level                                                                              |
| 49                                                             | Changed | The proposal asked for semicolons. The repository has none (`src/index.ts`, the generator's `semi: false`, every requirements sample)           |
| 52                                                             | Changed | No logger exists yet; library code stays silent and only the CLI output layer prints                                                            |
| 53                                                             | Changed | One config module per package (the proposed path was invented); environment RL-7268 covers the rest                                             |
| 54                                                             | Dropped | `no-magic-numbers` with only -1 to 2 allowed floods on hex lengths, HTTP codes and limits; code-shape's "literal in three files" covers repeats |
| 58                                                             | Changed | Adds the `c` convention for the flow context                                                                                                    |

### 4. TypeScript toolchain (59 to 67)

| #              | Verdict | Why                                                                                                                                                                         |
| -------------- | ------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 59, 60, 61, 63 | Kept    | ESLint and Prettier, as decided                                                                                                                                             |
| 62             | Kept    | As code-shape's duplication rule                                                                                                                                            |
| 64             | Changed | A PreToolUse block on `tsconfig*.json` would stop the first slice, which must add workspace tsconfigs; it became "shared tool config is its own commit" in the constitution |
| 65             | Changed | Next line only, reason after `--`                                                                                                                                           |
| 66             | Kept    | Constitution                                                                                                                                                                |
| 67             | Setup   | Git hooks (lefthook)                                                                                                                                                        |

### 5. Go runtime (68 to 90)

| #                                | Verdict | Why                                                                                                                                                                                                                     |
| -------------------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 68, 72 to 80, 82 to 84, 86 to 88 | Kept    | go. Rule 72 matches `runtime/cmd/guard/main.go` today                                                                                                                                                                   |
| 69                               | Changed | Removed `testifylint` (contradicts 87), `mnd` (noise), `prealloc` (micro), `godot` and the exported-comment requirement (doc comments are allowed, not required); added `gochecknoinits`, `gochecknoglobals`, `musttag` |
| 70                               | Covered | RL-cc7d; a new rule bans the `tool` directive that would break it                                                                                                                                                       |
| 71                               | Changed | No `panic` at all; `main` initialisation can return an error too                                                                                                                                                        |
| 81                               | Changed | The reason goes in the module doc, not a comment                                                                                                                                                                        |
| 85                               | Dropped | Doc comments are allowed, not required                                                                                                                                                                                  |
| 89                               | Changed | `ReadHeaderTimeout`, plus `http.ResponseController` for the SSE stream, which must not have a fixed write timeout                                                                                                       |
| 90                               | Changed | Always `time.Duration`, never an integer with a unit suffix                                                                                                                                                             |

### 6. Naming grammar (91 to 102)

| #         | Verdict | Why                                                                             |
| --------- | ------- | ------------------------------------------------------------------------------- |
| 91 to 100 | Covered | RL-36d9, RL-0ade, RL-3dd9, RL-972b, RL-6c84, RL-0527, RL-c6bf, RL-1104, RL-1e8e |
| 101       | Kept    | framework-surface (requirements section 6)                                      |
| 102       | Covered | RL-1c9b                                                                         |

### 7. Design principles (103 to 116)

| #                            | Verdict | Why                                                                                                        |
| ---------------------------- | ------- | ---------------------------------------------------------------------------------------------------------- |
| 103                          | Dropped | `Tool` carries about fourteen settings by design (requirements 5.1); a seven-member cap forbids the design |
| 104                          | Changed | The `switch` on step kind is allowed in the compiler, the guard's executor and the view                    |
| 105, 107, 111, 112, 113, 116 | Kept    | code-shape. 107 is requirements section 6: drivers are never imported                                      |
| 106                          | Dropped | A method count on interfaces adds little; the single-implementation rule does the work                     |
| 108                          | Changed | Seams named in the architecture doc rather than a new `docs/seams.md`                                      |
| 109                          | Kept    | code-shape, and `goconst` in go                                                                            |
| 110                          | Covered | `knip` (typescript), code-quality's dead-code rule                                                         |
| 114                          | Dropped | No React; no UI library is chosen                                                                          |
| 115                          | Dropped | Noise: flows read `c.order.total` by design                                                                |

### 8. Public API (117 to 125)

| #        | Verdict | Why                                                                                    |
| -------- | ------- | -------------------------------------------------------------------------------------- |
| 117      | Changed | `api.md` kept; the changeset half moved to setup, since changesets are not set up      |
| 118      | Dropped | Doc comments are allowed, not required                                                 |
| 119, 120 | Kept    | framework-surface                                                                      |
| 121      | Covered | RL-5511, plus contract's determinism rule                                              |
| 122      | Covered | api-design RL-8b30 and the node-library breaking-change rules                          |
| 123      | Changed | Per-module error catalog, the layout Paqad's module docs use, not one `docs/errors.md` |
| 124, 125 | Covered | environment RL-7268, RL-12e4, RL-54f2                                                  |

### 9. Contract (126 to 132)

| #        | Verdict | Why                                                                                 |
| -------- | ------- | ----------------------------------------------------------------------------------- |
| 126, 127 | Covered | RL-097f                                                                             |
| 128      | Changed | Allows `unevaluatedProperties: false`, which `plan.json` uses 12 times with `allOf` |
| 129      | Kept    | The examples do not cover every enum value today (tech debt)                        |
| 130      | Covered | The contract tests and Paqad checks                                                 |
| 131      | Changed | Lowercase dotted only: `data.flow` is not a past participle                         |
| 132      | Covered | Closed schemas already make the plan pure data                                      |

### 10. Security (133 to 150)

| #                    | Verdict | Why                                                                                     |
| -------------------- | ------- | --------------------------------------------------------------------------------------- |
| 133 to 143           | Covered | security-by-default, RL-cdbf to RL-66f3                                                 |
| 144 to 146, 148, 149 | Covered | Shared security (RL-fac9, RL-4890, RL-0c4f, RL-6c84), api-design RL-d041, ci-cd RL-a9d3 |
| 147                  | Changed | Merged into the driver package's `baori` block                                          |
| 150                  | Covered | ci-cd RL-3d8c; pinned action SHAs moved to setup                                        |

### 11. Observability (151 to 155)

| #        | Verdict | Why                                                                                                                   |
| -------- | ------- | --------------------------------------------------------------------------------------------------------------------- |
| 151, 152 | Changed | Baori's field names and redaction list in framework-surface, `log/slog` in go; the base is shared RL-6f5e and RL-493d |
| 153      | Covered | Shared RL-6a20, code-quality RL-f953                                                                                  |
| 154, 155 | Kept    | framework-surface                                                                                                     |

### 12. Tests (156 to 170)

| #                            | Verdict | Why                                                                                                                  |
| ---------------------------- | ------- | -------------------------------------------------------------------------------------------------------------------- |
| 156                          | Changed | TypeScript tests stay in `test/` (the current layout and every package's test script); Go tests sit next to the code |
| 157, 163, 166, 168, 169, 170 | Kept    | testing                                                                                                              |
| 158                          | Changed | One behaviour per test kept; "at most 3 expects" dropped                                                             |
| 159                          | Covered | Shared RL-2efa; time faking added                                                                                    |
| 160                          | Covered | Shared RL-365a, now backed by 95% branch coverage                                                                    |
| 161                          | Covered | Shared RL-83fd, node-library RL-853f                                                                                 |
| 162                          | Changed | `node:test` has no `vi.mock`; written for any mock of an own module                                                  |
| 164                          | Covered | Shared testing, the real-shipped-resource rule                                                                       |
| 165                          | Changed | Your rule: 95% lines, branches and functions, replacing 90% and 80%                                                  |
| 167                          | Covered | Paqad's fix proof (the `fix.proof_method` decision)                                                                  |

### 13. Living view (171 to 182)

| #                  | Verdict | Why                                                                                                  |
| ------------------ | ------- | ---------------------------------------------------------------------------------------------------- |
| 171 to 176, 180    | Dropped | They assume React; `packages/view` bundles plain TypeScript with esbuild and no UI library is chosen |
| 181                | Covered | Shared design-system rules                                                                           |
| 177, 178, 179, 182 | Kept    | living-view, without React specifics                                                                 |

### 14. Documentation and comments (183 to 191)

| #   | Verdict | Why                                                                                             |
| --- | ------- | ----------------------------------------------------------------------------------------------- |
| 183 | Changed | Your rule, in code-shape: doc comments above declarations, nothing inside code                  |
| 184 | Kept    | writing                                                                                         |
| 185 | Changed | README per package kept; module docs come from Paqad's module-documentation workflow            |
| 186 | Changed | Uses `docs/decisions-during-build.md`, which the constitution already names                     |
| 187 | Covered | Shared RL-e10c                                                                                  |
| 188 | Changed | Package READMEs and guides only; `docs/requirements.md` sketches an API that does not exist yet |
| 189 | Dropped | The requirements and the refund appendix are long on purpose; content rules cover page shape    |
| 190 | Changed | The banned words kept; the 30-word average dropped                                              |
| 191 | Dropped | Paqad manages `CLAUDE.md` and `AGENTS.md`                                                       |

### 15. Dependencies (192 to 198)

| #             | Verdict | Why                                                                                                                                                                                                           |
| ------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 192, 193, 196 | Kept    | framework-surface                                                                                                                                                                                             |
| 194           | Changed | ESM only (the repository is `"type": "module"` with import-only exports, and no requirement asks for CJS); `files` lists what ships, since the contract ships `schema` and `examples` and `baori` ships `bin` |
| 195           | Dropped | `workspace:*` is pnpm and Yarn syntax; npm workspaces, used here, use `*`                                                                                                                                     |
| 197           | Setup   | Dependabot                                                                                                                                                                                                    |
| 198           | Covered | `knip`                                                                                                                                                                                                        |

### 16 to 19. Git, pull requests, CI and release, GitHub settings (199 to 240)

| #                                          | Verdict | Why                                                                                                                                                                          |
| ------------------------------------------ | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 199 to 205, 207                            | Covered | Paqad's `delivery-policy.yaml` owns branch and commit naming (`{type}/{ticket}-{title_slug}`, `{type}({scope}): {summary}`); git RL-c1df, RL-6fcb, RL-ea76; pipeline RL-50fa |
| 216 to 218                                 | Covered | Paqad's review stage, code-review RL-b71c, RL-73cb, RL-3b88                                                                                                                  |
| 221, 222                                   | Covered | ci-cd RL-c5f0, RL-c17c                                                                                                                                                       |
| 206, 208 to 215, 219, 220, 223 to 238, 240 | Setup   | `docs/repository-setup.md`                                                                                                                                                   |
| 239                                        | Dropped | A community process, not a rule                                                                                                                                              |

### 20. Performance (241 to 246)

| #                  | Verdict | Why                                          |
| ------------------ | ------- | -------------------------------------------- |
| 241, 242, 243, 245 | Covered | Shared performance RL-dce5, RL-3d44, RL-5d76 |
| 244, 246           | Kept    | testing, as benchmark gates                  |

## Rules not in the list

| Rule                                                                        | File         | Source                                                                 |
| --------------------------------------------------------------------------- | ------------ | ---------------------------------------------------------------------- |
| Node built-ins with `node:`, relative imports end in `.js`                  | typescript   | The current code; TypeScript `NodeNext` resolution                     |
| No `tool` directive in `runtime/go.mod`                                     | go           | Go 1.24 tool directives add `require` lines, which would break RL-cc7d |
| Goroutines started with an owner (`sync.WaitGroup.Go`)                      | go           | Go 1.25                                                                |
| Tests never sleep: `testing/synctest`, `mock.timers`                        | go, testing  | Go 1.25 synctest, `node:test` mock timers                              |
| `go test -race` in the gate                                                 | go           | Go toolchain practice                                                  |
| `log/slog` with `runId` and `stepId`                                        | go           | Standard library structured logging, requirements 7.6                  |
| `ReadHeaderTimeout` and `http.ResponseController`                           | go           | gosec G112; the SSE stream needs per-request deadlines                 |
| No third-party test runner or assertion library                             | testing      | Keeps TypeScript on `node:test` and Go on the standard library         |
| Exported lists equal the schema's enums                                     | contract     | Met: `customEventNames` is generated from the schema                   |
| `seq` starts at 1 and increases by one                                      | contract     | The contract test and requirements 7.6                                 |
| A breaking plan change bumps the plan version; unknown versions are refused | contract     | `plan.json`'s `plan` constant                                          |
| Compiling is deterministic                                                  | contract     | RL-5511 needs byte-identical output                                    |
| Never "compliant"; claims only once their test passes                       | writing      | Requirements section 17                                                |
| No `--no-verify`; shared tool config in its own commit                      | constitution | Harness-engineering practice: deterministic checks are not bypassed    |

Sources consulted: the Node.js CLI reference (coverage thresholds added in v22.8.0), the Go 1.25 release notes and tours (`sync.WaitGroup.Go`, `testing/synctest`), Martin Fowler's and Thoughtworks' 2026 harness-engineering articles (deterministic checks first, every rule traced to a need), and the Biome v2 announcement (its type-aware rules cover about 75% of `typescript-eslint`'s, which is why ESLint was chosen).
