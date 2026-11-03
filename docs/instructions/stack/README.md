# Stack

Validated against the manifests on 3 November 2026 (`package.json`, the workspace `package.json` files, `runtime/go.mod`). Where `.paqad/project-profile.yaml` disagrees with the manifests, the manifests win; the differences are listed under "Detection drift" below and in `docs/instructions/tech-debt/`.

## In one paragraph

Baori is an npm workspaces monorepo with two languages. TypeScript is what developers write agents in (the SDK, the contract, the living view, the demo). Go is the runtime, the guard, which runs the compiled plan. The two meet at the contract: three JSON Schemas in `packages/contract/schema/`.

## Languages and toolchains

| Area | Language | Version required | Where it is declared |
| --- | --- | --- | --- |
| SDK, contract, view, demo | TypeScript 5.9, ES modules | Node 22 or later | root `package.json` `engines.node`, `tsconfig.base.json` |
| Runtime (the guard) | Go | Go 1.26 or later, standard library only | `runtime/go.mod` |

TypeScript compiler settings (`tsconfig.base.json`): target `ES2022`, `module` and `moduleResolution` `NodeNext`, `strict`, `verbatimModuleSyntax`, `isolatedModules`, `composite` project references from the root `tsconfig.json`.

## Package manager

npm workspaces, one lockfile: `package-lock.json` at the root. Workspaces, in the order the root `package.json` lists them:

| Workspace | npm name | State |
| --- | --- | --- |
| `packages/contract` | `@baori/contract` | Built: schemas, generated types, validators, tests |
| `packages/baori` | `baori` | Manifest only, no source yet |
| `packages/view` | `@baori/view` | Manifest only, no source yet |
| `examples/acme-shop` | `acme-shop` | Manifest only, no source yet |

All four are `private: true`; nothing is published.

## Dependencies

| Package | Runtime dependencies | Dev dependencies |
| --- | --- | --- |
| root | none | `typescript`, `tsx`, `@types/node` |
| `@baori/contract` | `ajv` (JSON Schema 2020-12), `ajv-formats` | `json-schema-to-typescript`, `yaml` |
| `baori` | `@baori/contract`, `@standard-schema/spec`, `yaml`; `zod` 4 as an optional peer | `zod` |
| `@baori/view` | `@baori/contract` | `esbuild` |
| `acme-shop` | `baori`, `zod` | none |
| `runtime` (Go) | none (rule RL-cc7d keeps it that way until the DBOS spike) | none |

## Testing

- TypeScript tests use Node's built-in test runner through `tsx --test test/*.test.ts`, with `node:assert/strict`. There is no Vitest or Jest.
- Go tests run with `go test ./...` from `runtime/`. There are no Go tests yet.

## Commands

| What | Command | Works today |
| --- | --- | --- |
| Install | `npm install` | yes |
| Test the contract | `npm test --workspace packages/contract` | yes, 5 tests |
| Test everything | `npm test` | yes, exits 0 (only the contract has tests) |
| Regenerate contract types | `npm run generate --workspace packages/contract` | yes |
| Build | `npm run build` | contract only; the other workspaces have no source |
| Typecheck | `npm run typecheck` (`tsc -b`) | no: three referenced workspaces have no `tsconfig.json` |
| Build the runtime | `npm run runtime:build` | no: points at `cmd/baori-runtime`, the command is `cmd/guard` |
| Run the guard | `cd runtime && go run ./cmd/guard version` | yes, prints `baori guard 0.1.0` |
| Dev server | `npm run dev` (`baori dev` in the demo) | no: the CLI is not written |

## Detection drift

`.paqad/project-profile.yaml` was written by onboarding and is out of step with the repository:

- It names Vitest and `npm test -- --reporter=tap`; the repository uses `node:test` through `tsx`.
- It lists `pnpm-lock.yaml` and per-package lockfiles; only the root `package-lock.json` exists.
- It names the project "paqad project"; the project is Baori.
- It has no entry for the Go toolchain.

Correct the profile through Paqad's onboarding refresh rather than by hand.
