# Tech debt

Found while writing these docs on 3 November 2026. Each item says how it was seen and the fix.

| # | Item | Seen by | Fix |
| --- | --- | --- | --- |
| 1 | `npm run typecheck` fails: the root `tsconfig.json` references `packages/baori`, `packages/view` and `examples/acme-shop`, none of which has a `tsconfig.json` | running `tsc -b` (TS5083 three times) | Fixed on 3 November 2026 (Add each `tsconfig.json` with its first source, or drop the reference until then) |
| 2 | `npm run runtime:build` builds `./cmd/baori-runtime`, but the command lives at `runtime/cmd/guard` | reading the root `package.json` | Fixed on 3 November 2026 (Point the script at `./cmd/guard` (and decide the binary name)) |
| 3 | `customEventNames` in `packages/contract/src/index.ts` lists 12 names; the `CUSTOM` enum in `schema/events.json` has 21 (missing `wait.started`, `wait.ended`, `fallback.used`, `approval.skipped`, `write.sent`, `write.reconciled`, `run.parked`, `approval.bound`, `approval.refused`) | comparing the two | Fixed on 3 November 2026 (Derive the list from the schema, or add the nine names, with a test that they match) |
| 4 | `packages/contract/examples/refund/APPENDIX.md` no longer matches the example files: its `agent.yaml`, `plan.json` and `events.jsonl` blocks all differ (for example `alerts: slack:#support-ai` against `alerts: { slack: '#support-ai' }`, and the appendix has no `secrets`, `unique` or `manual-refund`) | comparing each block with its file | Regenerate the appendix from the files, or mark it historical |
| 5 | `.paqad/project-profile.yaml` names Vitest, pnpm lockfiles and "paqad project", and has no Go toolchain | comparing with the manifests | Refresh onboarding (see `docs/instructions/stack/`) |
| 6 | The constitution points at `docs/decisions-during-build.md` and "the design's test table"; neither is in the repository | reading `rules/baori/constitution.md` | Create `docs/decisions-during-build.md` with the first decision; add the low-level design or its test table |
| 7 | The `baori`, `@baori/view` and `acme-shop` workspaces declare `test` scripts with no test files; `npm test` passes them with 0 tests | running `npm test` | Expected until their slice step starts; no action now |

## Against the rules added on 3 November 2026

The rules in `docs/instructions/rules/baori/` that the existing code does not meet yet.

| # | Item | Seen by | Fix |
| --- | --- | --- | --- |
| 8 | `@baori/contract` coverage is 91.95% lines, 84.62% branches, 100% functions; the bar is 95% for each (testing.md) | running the tests with `--test-coverage-*=95` | Fixed on 3 November 2026 (Add tests for the uncovered branches, then put the flags in the package's `test` script) |
| 9 | `engines.node` is `>=22`, but the coverage threshold flags need Node 22.8.0 | the Node.js CLI reference | Fixed on 3 November 2026 (Raise `engines.node` to `>=22.8` in the root and every workspace) |
| 10 | Comments inside function bodies: `src/index.ts` line 88 and `scripts/generate-types.ts` lines 18 to 23 (code-shape.md) | reading the files | Fixed on 3 November 2026 (Move each reason to the contract's module doc and delete the comment) |
| 11 | `tsconfig.base.json` lacks `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`, `noImplicitOverride` and `noFallthroughCasesInSwitch` (typescript.md) | reading the file | Fixed on 3 November 2026 (Turn them on in their own commit and fix what they find) |
| 12 | `src/index.ts` uses non-null assertions on `getSchema(...)!` three times, and `walkPlan` takes four parameters (typescript.md, code-shape.md) | reading the file | Fixed on 3 November 2026 (Look the validators up once at compile time with a typed lookup; give `walkPlan` an options object for `prefix` and `depth`) |
| 13 | The refund example uses 9 of the 12 step kinds (no `sequence`, `waitFor`, `each`) and 11 of the 21 custom event names (contract.md) | listing kinds and names in the example | Add examples that use the rest, each with a test |
| 14 | The tools report on the existing code: knip unused dependencies in the empty `baori` and `view` workspaces, osv-scanner one medium advisory in `minimatch` 10.2.6 (a dependency of ESLint and `typescript-eslint`; fixed in 11.0.1). The ESLint and Prettier findings in the contract package were fixed on 3 November 2026 | running each npm script | Kept open: the knip findings clear when the workspaces get source; take the `minimatch` fix when ESLint ships it |
| 15 | `packages/baori/api.md`, the module error catalogs and `docs/decisions-during-build.md` do not exist yet (framework-surface.md, writing.md) | listing the files | Create each with the first code that needs it |
| 16 | None of the Baori rule scripts is registered: the compiled map reports 0 script-enforced rules | `paqad-ai rules compile` | Run "generate rule scripts" (see `docs/instructions/rules/baori/README.md`) |
| 17 | `TD-01M6GNG49BM9J5M5S77FFET0EH`: the `fn.errors ?? []` fallback in the contract's check function cannot be reached, so it is an uncovered branch | review of the coverage change | Deferred: remove the fallback or prove it with a typed guard in its own change |
