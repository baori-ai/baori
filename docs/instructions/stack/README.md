# Stack

Validated against the manifests on 3 November 2026 (`package.json`, the workspace `package.json` files, `runtime/go.mod`). Where `.paqad/project-profile.yaml` disagrees with the manifests, the manifests win; the differences are listed under "Detection drift" below and in `docs/instructions/tech-debt/`.

## In one paragraph

Baori is an npm workspaces monorepo with two languages. TypeScript is what developers write agents in (the SDK, the contract, the living view, the demo). Go is the runtime, the guard, which runs the compiled plan. The two meet at the contract: three JSON Schemas in `packages/contract/schema/`.

## Languages and toolchains

| Area | Language | Version required | Where it is declared |
| --- | --- | --- | --- |
| SDK, contract, view, demo | TypeScript 5.9, ES modules | Node 25 or later | root `package.json` `engines.node`, `tsconfig.base.json` |
| Runtime (the guard) | Go | Go 1.26 or later, standard library only | `runtime/go.mod` |

TypeScript compiler settings (`tsconfig.base.json`): target `ES2022`, `module` and `moduleResolution` `NodeNext`, `strict`, `verbatimModuleSyntax`, `isolatedModules`, `composite` project references from the root `tsconfig.json`. A project and the demo extend `baori/tsconfig.starter.json` instead: the same strict flags without `noImplicitOverride`, and no `composite`.

## Package manager

npm workspaces, one lockfile: `package-lock.json` at the root. Workspaces, in the order the root `package.json` lists them:

| Workspace | npm name | State |
| --- | --- | --- |
| `packages/contract` | `@baori/contract` | Built: schemas, generated types, validators, tests |
| `packages/baori` | `baori` | Built: step classes, flow builder, compiler, tests |
| `packages/view` | `@baori/view` | Manifest only, no source yet |
| `examples/acme-shop` | `acme-shop` | Source: the refund and fraud-check agents, tests |

All four are `private: true`; nothing is published.

## Dependencies

| Package | Runtime dependencies | Dev dependencies |
| --- | --- | --- |
| root | none | `typescript`, `tsx`, `@types/node`, `yaml` |
| `@baori/contract` | `ajv` (JSON Schema 2020-12), `ajv-formats` | `json-schema-to-typescript`, `yaml` |
| `baori` | `@baori/contract`, `@standard-schema/spec`, `yaml`; `zod` 4 as an optional peer | `zod` |
| `@baori/view` | `@baori/contract` | `esbuild` |
| `acme-shop` | `baori`, `zod` | none |
| `runtime` (Go) | none (rule RL-cc7d keeps it that way until the DBOS spike) | none |

## Testing

- TypeScript tests use Node's built-in test runner through `tsx --test`, with `node:assert/strict`: `test/*.test.ts` in framework code (the root and `packages/`) and `tests/*/*.test.ts` in an application such as `examples/acme-shop`. There is no Vitest or Jest.
- Go tests run with `npm run test:go` (`go test -race -cover ./...` from `runtime/`): 464 top-level test functions on 4 November 2026, using the standard `testing` package and the stub worker in `internal/worker/workertest`. Events are checked against `events.json` by the Go checker in `internal/schema`.
- `test/guard-acceptance.test.ts` runs the Go tests proving each acceptance criterion of the guard, plus lint and the coverage floor, one TypeScript test per criterion, with the table of proving tests in `test/guard-acceptance-proofs.ts` and its later rows in `test/guard-acceptance-proofs-later.ts`. It exists because paqad's acceptance check does not read `_test.go` files, and can go once it does (decision D-01M6JKVDQH2F6EH6KVRHC3VCWN). `test/guard-load-acceptance.test.ts` does the same for the criteria of change 01M6K6D6H9B7D6HW3JH5ZRXY5A, with its table in `test/guard-load-acceptance-proofs.ts` and the records two of its items read in `test/guard-load-records/`, since that change's ids overlap the earlier ones.

## Commands

| What | Command | Works today |
| --- | --- | --- |
| Install | `npm install` | yes |
| Test the contract | `npm test --workspace packages/contract` | yes, 19 tests, with a 95% line, branch and function coverage gate on `src` |
| Test everything | `npm test` | yes, exits 0 (the contract, baori, acme-shop and tooling tests) |
| Test the SDK | `npm test --workspace packages/baori` | yes, 543 tests, with a 95% line, branch and function coverage gate on `src` |
| Test the demo | `npm test --workspace examples/acme-shop` | yes, 36 tests |
| Test the tooling setup | `npm run test:tooling` (`test/*.test.ts`) | yes, 143 tests: 18 in `tooling.test.ts`, 51 in `guard-acceptance.test.ts`, 1 in `plan-parity.test.ts`, 34 in `guard-load-acceptance.test.ts`, 6 in `refund-acceptance.test.ts`, 11 in `rule-lists.test.ts`, 2 in `import-case.test.ts`, 20 in `restructure-acceptance.test.ts` |
| Test everything as TAP | `npm run test:tap` (what paqad's checks run) | yes, 741 TAP tests, then the Go tests; paqad's checks count 752 results, one for each of the 11 Go packages |
| Regenerate contract types | `npm run generate --workspace packages/contract` | yes |
| Build | `npm run build` (builds `packages/contract`, then `packages/baori`) | yes; `@baori/view` and `acme-shop` are not in it yet |
| Typecheck | `npm run typecheck` (`tsc -b`) | yes |
| Build the runtime | `npm run runtime:build` | yes, builds `runtime/bin/baori-guard` from `cmd/guard` |
| Test the runtime | `npm run test:go` | yes, 464 test functions, with the race detector and coverage |
| Run the guard | `cd runtime && go run ./cmd/guard serve` | yes: the runtime is built against a stub worker, and it needs compiled plans in `.baori/plans`. `guard version` prints `baori guard 0.1.0` |
| Dev server | `npm run dev` (`baori dev` in the demo) | no: the CLI is not written |
| Lint TypeScript | `npm run lint` (ESLint, `typescript-eslint` strict-type-checked) | yes, 0 findings |
| Check formatting | `npm run format:check` (Prettier) | yes, clean |
| Unused code and dependencies | `npm run knip` | yes, reports an unused dependency and unresolved imports in `packages/view`, which has no source yet |
| Duplicated code | `npm run duplicates` (jscpd) | yes, 0 clones |
| Lint Go | `npm run lint:go` (`golangci-lint`, `runtime/.golangci.yml`) | yes, 0 issues |
| Vulnerability scan | `npm run vulncheck` (`govulncheck`, `osv-scanner`) | yes, one medium advisory in a dev dependency |

## Lint and format tooling

One root config per tool: `eslint.config.js` (type-aware through `tsconfig.eslint.json`), `.prettierrc.json` and `.prettierignore` (no semicolons, single quotes, trailing commas, width 100), `knip.json`, `.jscpd.json`, `lefthook.yml`, and `runtime/.golangci.yml` (golangci-lint v2, with `gofumpt` and `goimports` as formatters). The npm tools are root dev dependencies. `golangci-lint`, `gofumpt` and `osv-scanner` come from Homebrew and `goimports` and `govulncheck` from `go install`, so `runtime/go.mod` keeps no dependencies (RL-cc7d).

Git hooks: `lefthook.yml` runs Prettier and ESLint on staged TypeScript and JavaScript files and `gofumpt` on staged Go files before a commit. Paqad's own `commit-msg` and `pre-push` hooks stay as they are. Activate the lefthook hooks once per clone with `npx lefthook install`.

## Detection drift

`.paqad/project-profile.yaml` was written by onboarding and is out of step with the repository:

- Fixed on 3 November 2026: the test command is now `npm run test:tap` and the runner `node-test`, so paqad reads the results.
- It lists `pnpm-lock.yaml` and per-package lockfiles; only the root `package-lock.json` exists.
- It names the project "paqad project"; the project is Baori.
- It has no entry for the Go toolchain.

Correct the profile through Paqad's onboarding refresh rather than by hand.
