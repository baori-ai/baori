# Tech debt

Found while writing these docs on 3 November 2026. Each item says how it was seen and the fix.

| # | Item | Seen by | Fix |
| --- | --- | --- | --- |
| 1 | `npm run typecheck` fails: the root `tsconfig.json` references `packages/baori`, `packages/view` and `examples/acme-shop`, none of which has a `tsconfig.json` | running `tsc -b` (TS5083 three times) | Add each `tsconfig.json` with its first source, or drop the reference until then |
| 2 | `npm run runtime:build` builds `./cmd/baori-runtime`, but the command lives at `runtime/cmd/guard` | reading the root `package.json` | Point the script at `./cmd/guard` (and decide the binary name) |
| 3 | `customEventNames` in `packages/contract/src/index.ts` lists 12 names; the `CUSTOM` enum in `schema/events.json` has 21 (missing `wait.started`, `wait.ended`, `fallback.used`, `approval.skipped`, `write.sent`, `write.reconciled`, `run.parked`, `approval.bound`, `approval.refused`) | comparing the two | Derive the list from the schema, or add the nine names, with a test that they match |
| 4 | `packages/contract/examples/refund/APPENDIX.md` no longer matches the example files: its `agent.yaml`, `plan.json` and `events.jsonl` blocks all differ (for example `alerts: slack:#support-ai` against `alerts: { slack: '#support-ai' }`, and the appendix has no `secrets`, `unique` or `manual-refund`) | comparing each block with its file | Regenerate the appendix from the files, or mark it historical |
| 5 | `.paqad/project-profile.yaml` names Vitest, pnpm lockfiles and "paqad project", and has no Go toolchain | comparing with the manifests | Refresh onboarding (see `docs/instructions/stack/`) |
| 6 | The constitution points at `docs/decisions-during-build.md` and "the design's test table"; neither is in the repository | reading `rules/baori/constitution.md` | Create `docs/decisions-during-build.md` with the first decision; add the low-level design or its test table |
| 7 | The `baori`, `@baori/view` and `acme-shop` workspaces declare `test` scripts with no test files; `npm test` passes them with 0 tests | running `npm test` | Expected until their slice step starts; no action now |
