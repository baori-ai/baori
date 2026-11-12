# Baori constitution

The rules every change to this repository follows. They come from the governing principle (more code, less AI) and the five qualities: the framework carries the complexity; the person enjoys writing it; the result is explainable to a non-coder; easy for AI to predict, easy for a human to understand; secure by default, invisibly. Rules that code can check are checked by scripts under `.paqad/scripts/rules/baori/`; the rest are read and followed.

<!-- trigger: ** -->

- More code, less AI. If code can do it, code does it. The framework itself never calls a model: nothing under `packages/` or `runtime/` imports a model provider SDK or sends a request to a model API. Model calls belong to the guard's adapters and nowhere else: a model API host may be named only in Go code directly inside `runtime/internal/models/<driver>/`, one folder per driver, and no model provider SDK is imported there either. <!-- @rule RL-8808 -->
- Nothing new to learn beyond step, agent and `agent.yaml`. A public API must be something a TypeScript developer already knows how to use; a new concept needs a decision in the project log before it is written. <!-- @rule RL-1c9b -->
- Every piece is visible on the living view. A step kind, status, event or setting that the view cannot draw is not finished. Where the view cannot know, it says so. <!-- @rule RL-6887 -->
- Defaults never make something more permissive. A default for access, hosts, data classes, risk, budgets or approvals is always the narrower choice. <!-- @rule RL-b6bf -->
- Every build error is a sentence that says the fix. The compiler raises `BuildError` with a message a person can act on ("refund uses tool issue-refund, but app/support/agents/refund/agent.yaml does not declare it. Add it under tools:"). MUST NOT throw a bare `Error` from compiler or dev-command code. <!-- @rule RL-6d9c -->
- The contract is the source of truth. A change to a schema under `packages/contract/schema/` ships in the same change with its example under `packages/contract/examples/` and its test; `packages/contract/src/types.ts` is generated and MUST NOT be edited by hand. <!-- @rule RL-097f -->
- A hand-written plan and the compiled plan of the same agent are identical. The refund example in `packages/contract/examples/refund/plan.json` is what the compiler must produce for the refund classes; a change to either changes both. <!-- @rule RL-5511 -->
- The Go runtime uses the standard library only in the first slice. `runtime/go.mod` MUST NOT list a dependency before the DBOS compatibility spike adds the first one deliberately. <!-- @rule RL-cc7d -->
- No em dashes anywhere: not in code, comments, docs, error messages, generated files or commit messages. Use a comma, a colon, parentheses or a new sentence. <!-- @rule RL-3a5b -->
- Change only what the request requires. MUST NOT refactor, reformat, rename or reorder unrelated code in the same change. <!-- @rule RL-b2e3 -->
- Pair every behaviour change with a test that exercises it, and run that test before calling the work done. A step of the first slice is done when its row in the design's test table is green. <!-- @rule RL-ad8f -->
- Do not widen the first slice. `each`, `branch`, `race`, `group`, `repeat`, durability on DBOS, real model calls, the sandbox and the fence come after the milestone; a design detail that is missing is settled by the simplest reading and written to `docs/decisions-during-build.md`. <!-- @rule RL-a00e -->
- MUST NOT commit with `--no-verify` or otherwise skip the hooks and gates; a failing check is fixed, not bypassed. <!-- @rule RL-469f -->
- A change to shared tool configuration (`tsconfig.base.json`, the root ESLint and Prettier configs, the Go lint config, the CI workflows) is its own commit, never mixed into a feature. A workspace `tsconfig.json` that only extends the base is not shared configuration. <!-- @rule RL-a874 -->
- A change that departs from the design text keeps the departure as small as possible, logs it in docs/decisions-during-build.md and brings the design document in line in the same change. <!-- @rule RL-1340 discovered:rd-20261112-100935 -->
- A limit accepted for now is named in the docs and recorded as a tech debt entry, with a test that pins today's behaviour. <!-- @rule RL-0671 discovered:rd-20261112-100935 -->
