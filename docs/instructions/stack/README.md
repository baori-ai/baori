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
| `packages/baori` | `baori` | Built: step classes, flow builder, compiler, the worker, the fakes, the CLI (`baori build`, `baori dev`), tests |
| `packages/view` | `@baori/view` | Built: the Vite and React view, its tests, `src/tokens.css`, `public/brand.html` and the bundled fonts |
| `examples/acme-shop` | `acme-shop` | Source: the refund and fraud-check agents, tests |

All four are `private: true`; nothing is published.

## Dependencies

| Package | Runtime dependencies | Dev dependencies |
| --- | --- | --- |
| root | none | `typescript`, `tsx`, `@types/node`, `yaml` |
| `@baori/contract` | `ajv` (JSON Schema 2020-12), `ajv-formats` | `json-schema-to-typescript`, `yaml` |
| `baori` | `@baori/contract`, `@baori/view`, `@standard-schema/spec`, `yaml`; `zod` 4 as an optional peer | `zod` |
| `@baori/view` | `@baori/contract`, `react`, `react-dom`, `@dagrejs/dagre` | `vite`, `playwright`, `axe-core`, `typescript`, `tsx`, `@types/node`, `@types/react`, `@types/react-dom` |
| `acme-shop` | `baori`, `zod` | none |
| `runtime` (Go) | none (rule RL-cc7d keeps it that way until the DBOS spike) | none |

## Testing

- TypeScript tests use Node's built-in test runner through `tsx --test`, with `node:assert/strict`: `test/*.test.ts` in framework code (the root and `packages/`) and `tests/*/*.test.ts` in an application such as `examples/acme-shop`. There is no Vitest or Jest.
- Go tests run with `npm run test:go` (`go test -race -cover ./...` from `runtime/`): 658 top-level test functions, counted from the source on 7 November 2026, in 15 packages with tests out of 16, using the standard `testing` package and the stub worker in `internal/worker/workertest`. `test/worker-parity.test.ts` runs the conformance table against the real worker. Events are checked against `events.json` in the Go tests by `schematest.CompileEvents`, which `test/event-check-agreement.test.ts` holds to ajv.
- `test/guard-acceptance.test.ts` runs the Go tests proving each acceptance criterion of the guard, plus lint and the coverage floor, one TypeScript test per criterion, with the table of proving tests in `test/guard-acceptance-proofs.ts` and its later rows in `test/guard-acceptance-proofs-later.ts`. It exists because paqad's acceptance check does not read `_test.go` files, and can go once it does (decision D-01M6JKVDQH2F6EH6KVRHC3VCWN). `test/guard-load-acceptance.test.ts` does the same for the criteria of change 01M6K6D6H9B7D6HW3JH5ZRXY5A, with its table in `test/guard-load-acceptance-proofs.ts` and the records two of its items read in `test/guard-load-records/`, since that change's ids overlap the earlier ones.

## Commands

| What | Command | Works today |
| --- | --- | --- |
| Install | `npm install` | yes |
| Test the contract | `npm test --workspace packages/contract` | yes, 71 tests on 7 November 2026, with a 95% line, branch and function coverage gate on `src` |
| Test everything | `npm test` | yes, after `npm run build`, it passes end to end on 7 November 2026: 71 contract, 932 SDK, 287 view, 41 demo and 513 tooling tests with no failures, then the Go tests of the 15 packages that have them |
| Test the view | `npm test --workspace packages/view` | yes, after `npm run build` and with Chromium installed, 287 tests on 7 November 2026, with a 95% line, branch and function coverage gate on `src/state`, `src/diagram` and `src/data` |
| Test the SDK | `npm test --workspace packages/baori` | yes, 932 tests on 7 November 2026, with a 95% line, branch and function coverage gate on `src` |
| Test the demo | `npm test --workspace examples/acme-shop` | yes, 41 tests on 7 November 2026 |
| Test the tooling setup | `npm run test:tooling` (`test/*.test.ts`) | yes, after `npm run build`, 513 tests on 7 November 2026: 511 pass, 2 are skipped, and none fail |
| Test everything as TAP | `npm run test:tap` (what paqad's checks run) | yes, 1844 TAP tests, then the Go tests of the 15 packages with tests, on 7 November 2026. The view's `scripts/run-tests.ts` puts the reporter `NODE_OPTIONS` names in place of its screen reporter, so the whole run prints TAP, the lcov is still written and the per-file floor still runs |
| Regenerate contract types | `npm run generate --workspace packages/contract` | yes |
| Build | `npm run build` (builds `packages/contract`, `packages/baori`, then `packages/view`) | yes; `acme-shop` is not in it. `npm test` runs no build: a test that reads the view bundle fails with a sentence naming the build when it is missing or stale |
| Install the walk's browser | `npx playwright install chromium`, once per machine | yes; there is no postinstall download, and `packages/view/test/walk.test.ts` fails naming this command when Chromium is missing |
| Typecheck | `npm run typecheck` (`tsc -b`) | yes |
| Build the runtime | `npm run runtime:build` | yes, builds `runtime/bin/baori-guard` from `cmd/guard` |
| Test the runtime | `npm run test:go` | yes, 658 test functions on 7 November 2026, with the race detector and coverage. The guard's `testclock` build tag adds `POST /api/clock`, which moves the scheduler's clock, from this machine and with the dev key only. The entries acceptance test builds the guard with it; the shipped guard has no such route |
| Run the guard | `cd runtime && go run ./cmd/guard serve` | yes: it needs compiled plans in `.baori/plans` and a worker. `baori dev` starts both for you; run by hand, a program starts the worker with `startWorker` from `baori/worker`. `guard version` prints `baori guard 0.1.0` |
| Build the plans | `baori build`, from a project's folder (`npm run build --workspace examples/acme-shop` for the demo) | yes, after `npm run build`: writes `.baori/plans/<agent>.json` for each agent and `.baori/entries.json` from `entries/`. An open route stops it for any target but localhost |
| List the ways in | `baori entries:list`, from a project's folder, `--json` for tools | yes: the kind, address, agent, module, auth and rate limit of every route. `baori dev` prints the same table at startup, under the view link |
| Manage keys | `baori key:create <name> --can <perm,...> [--expires <days>d]`, `baori key:list`, `baori key:revoke <name>` | yes: they write `.baori/keys.json`, which holds hashes only. See [keys](../keys/README.md) |
| Dev server | `baori dev`, from a project's folder (`npm run dev` at the root runs it in the demo) | yes, after `npm run build`, on fakes, with Go installed, on Mac and Linux only, from a clone of this repository. Limits: [the CLI](../../modules/framework/features/cli/business.md#limits), including that a repeated order in one `baori dev` fails at the refund, which the demo's four samples reach on a fifth Play |
| Check the rules | `npm run rules` | yes, 51 scripts, no findings and every fixture judged right on 7 November 2026; it needs paqad-ai, see below |
| Lint TypeScript | `npm run lint` (ESLint, `typescript-eslint` strict-type-checked) | yes, 0 findings |
| Check formatting | `npm run format:check` (Prettier) | yes, clean |
| Unused code and dependencies | `npm run knip` | yes, it exits 1 and is no gate: it reports the unresolved `tap` reporter of `test:tap`, and the `paqad-ai` binary the tests call, which no manifest lists |
| Duplicated code | `npm run duplicates` (jscpd) | yes, 0 clones |
| Lint Go | `npm run lint:go` (`golangci-lint`, `runtime/.golangci.yml`) | yes, 0 issues on 5 November 2026 at 5ba5116 |
| Vulnerability scan | `npm run vulncheck` (`govulncheck`, `osv-scanner`) | yes, one medium advisory in a dev dependency |

## The rules check

`npm run rules` calls paqad's runner, `runRuleScripts` from `paqad-ai/rule-scripts`, over the tracked tree, then runs every script's pass and fail fixtures. It fails on any finding of any severity, with no baseline, so a heuristic rule that only warns in paqad blocks here. It reports a script that crashes, writes to stderr or misjudges its fixtures apart from a finding in the code, so a script has no warning channel: what it wants to say is a finding. It exits non-zero when no file is tracked or the map registers no script. It also exits non-zero when a rule stays unjudged while every script passes: the map is stale against the rule files (`isRuleScriptMapStale`), `.paqad/capability-lock.json` disagrees with the map or a registered script, a deterministic or heuristic rule names a script the map does not register for it, or any entry has `fixtures_passed` other than true. paqad does not export its digest function, so `loadPaqadDigest` in `scripts/find-paqad.mjs` takes `computeRuleScriptsDigest` from the chunk of paqad's package that defines it, and `scripts/rule-map-check.mjs` compares the lock with it on every run. So when paqad's digest input changes, `npm run rules` fails at once, and the failure names the fix: run `paqad-ai rules compile` with that paqad, then commit the map and the lock, which clears it. If the function cannot be reached, the failure says that and that the lock was not compared; if an export the run calls is gone, it names the export and exits non-zero. So every commit that edits a rule file or a registered script runs `paqad-ai rules compile` and commits the map and the lock with it. Compile keeps a rule's scripts only while the rule's text is unchanged, so after a text edit it drops them, the run then names the claim, and each script goes back through paqad's register script: `node ~/.paqad-ai/current/base/skills/rule-script-generator/scripts/register-script.mjs <project-root> <script-path> <rule-id> <kind> <scope>`. A commit that touches neither leaves the check green. Two branches that each compiled conflict in the map and the lock: take one side of both, then run `paqad-ai rules compile` and commit, since compile refuses a map that still holds conflict markers. A script the other side's text edit dropped then goes back through the register script. It finds paqad-ai on the PATH, then through `.paqad/framework-path.txt`; with neither it exits non-zero with a sentence naming the install step, `npm install -g paqad-ai`.

It judges the files `git ls-files` lists, as they are on disk now, not as any commit holds them. So a file not yet added gets no judgement of its own; an uncommitted fix turns a red commit green at push, and a staged version that differs from the disk is not the one read; and a tracked file deleted from disk is not judged. "Only tracked files" is not the whole truth either: a script that walks a folder (`contract/003`, `constitution/003`, `code-shape/003`, `go/004`, `testing/003`) also reads what git does not track, so an untracked example can satisfy `contract/003`, and an untracked example that does not parse fails the run. `test/rules-sweep-limits.test.ts` holds these limits. It never accepts paqad's reused report, which cannot see a removed `typescript`: on a reuse it deletes `.paqad/scripts/rules/.cache/report.json` and runs again. It leaves out a rule script's own fixtures under `.paqad/scripts/rules/` and woff2 files, and nothing else; every other `__fixtures__` folder is judged. Three things stay exempt, each for one rule: `RL-dfe9` exempts fixtures in its own text, `code-shape/005` leaves out `packages/baori/test/__fixtures__/modules/app/finance/agents/ledger/Ledger.ts` and `testing/003` leaves out `packages/baori/test/__fixtures__/worker-shop/app/fakes/ignored.test.ts`, because those two files break the rule on purpose for the tests that read them. View code follows the rules in `docs/instructions/rules/react/`. `packages/view/test/walk.test.ts` runs axe on the real page and `packages/view/test/bundle-size.test.ts` holds the size limit, at test time. The 60 second acceptance test, `test/living-view-acceptance.test.ts`, warms the Go build cache first, so a cold `go build` is outside its clock.

On 6 November 2026, by hand from a scratch folder and not in any repo check, axe-core 4.14.0 ran on `packages/view/public/brand.html` with no violation: Chrome 156 served and from a file path, and Firefox 159 from a file path, each in both themes. In every run axe left the same eight `color-contrast` nodes for review, the `aria-hidden` shape glyphs of the data class chips, which it reads as holding no text. Firefox from a file path with reduced motion set shows no animation and no movement of the motion samples. Firefox's WebDriver BiDi reports no `file://` load, so its only request evidence is its own `css_loader` and `userfonts` logs. One run's logs named `tokens.css` and the three fonts, from the local paths, and no web host beyond those Firefox contacts on `about:blank`. A later run gave empty logs, so that evidence comes from the one run and was not repeated, and Firefox's requests are not otherwise proven. Safari is not checked: `safaridriver` refuses a session until "Allow remote automation" is on in Safari's Developer settings, which is the owner's step.

A lefthook pre-push job runs it. A second job runs `paqad-ai git-workflow check-push`, the same check as the paqad hook, because `lefthook install` renames that hook to `.git/hooks/pre-push.old` and does not run it. Lefthook syncs its hooks on its next run after `lefthook.yml` changes, so this happens by itself. Both jobs always run where the push carries a new commit, and either one stops the push. When the pushed commit equals the branch's upstream, lefthook skips both, since nothing new is pushed.

Gaps the owner accepted, and one to watch:

| Gap | What it means |
| --- | --- |
| A fresh clone | Uncovered until hooks are installed, by `npm install` or `npx lefthook install` |
| `--no-verify` | Skips the job |
| A laptop without paqad | Cannot push, because `npm run rules` exits non-zero there |
| No server check | There is no `.github` folder, so the pre-push job is the only automatic stop, beside the pre-commit prettier, eslint, gofumpt and `pre-push-hook-intact` jobs |
| `paqad-ai update` after lefthook owns the hook | Tracked in [TD-01M6REMJCSJQWJV707ENGW9J4Z](../tech-debt/TD-01M6REMJCSJQWJV707ENGW9J4Z.md): paqad's installer does not see its check in lefthook's file and appends its block to it, and that block's exit status then replaces lefthook's, so a failed job no longer stops the push. Delete the two appended lines from `.git/hooks/pre-push` to restore it |

## Lint and format tooling

One root config per tool: `eslint.config.js` (type-aware through `tsconfig.eslint.json`), `.prettierrc.json` and `.prettierignore` (no semicolons, single quotes, trailing commas, width 100), `knip.json`, `.jscpd.json`, `lefthook.yml`, and `runtime/.golangci.yml` (golangci-lint v2, with `gofumpt` and `goimports` as formatters). The npm tools are root dev dependencies. `golangci-lint`, `gofumpt` and `osv-scanner` come from Homebrew and `goimports` and `govulncheck` from `go install`, so `runtime/go.mod` keeps no dependencies (RL-cc7d).

Git hooks: `lefthook.yml` runs Prettier and ESLint on staged TypeScript and JavaScript files and `gofumpt` on staged Go files before a commit. Its `pre-push-hook-intact` job, and `test/pre-push-hook.test.ts` in `npm test`, fail when that hook exists and does not run lefthook, or when anything follows lefthook's call in `.git/hooks/pre-push`, which `paqad-ai update` causes: run `npx lefthook install --force` after an update. This finds the problem at the next commit or test run and does not prevent it, see `TD-01M6REMJCSJQWJV707ENGW9J4Z`. Its pre-push jobs are under [The rules check](#the-rules-check). Paqad's own `commit-msg` hook stays as it is. Activate the lefthook hooks once per clone with `npx lefthook install`.

## Detection drift

`.paqad/project-profile.yaml` was written by onboarding and is out of step with the repository:

- Fixed on 3 November 2026: the test command is now `npm run test:tap` and the runner `node-test`, so paqad reads the results.
- It lists `pnpm-lock.yaml` and per-package lockfiles; only the root `package-lock.json` exists.
- It names the project "paqad project"; the project is Baori.
- It has no entry for the Go toolchain.

Correct the profile through Paqad's onboarding refresh rather than by hand.
