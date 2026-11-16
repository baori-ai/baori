# Baori's rules, in Paqad's shape

A rule is a markdown bullet in `docs/instructions/rules/**/*.md` ending in `<!-- @rule RL-xxxx -->`. The id is the first four hex characters of `sha256("<file path>\0<bullet text>")`, which is what `paqad-ai rules compile` mints; the markers in these three files were computed the same way, so compile will keep them. Paqad classifies each rule as deterministic, heuristic or unverifiable and records that in `docs/instructions/rules/rule-script-map.yml` (one entry per rule: id, source, text, text hash, verifiability, `enforced_by`, scripts). A deterministic or heuristic rule is enforced by a script; an unverifiable rule is read and followed.

## The script contract

Scripts are Node ESM files at `.paqad/scripts/rules/<mirror of the rule path>/<rule-file>/NNN-name.mjs`, so a rule in `docs/instructions/rules/baori/constitution.md` has its scripts in `.paqad/scripts/rules/baori/constitution/`. The header carries `rule_id`, `source`, `kind` (deterministic or heuristic), `scope` (`changed-files` or `whole-tree`), `runtime: node` and `per_file: true` when a file's findings depend only on that file. The engine spawns `node <script>` with `{ projectRoot, files }` on stdin and reads `{ rule_id, kind, findings }` from stdout, a finding being `{ file, line, message, severity }` with severity one of critical, blocker, high, medium, low, nit, info. Thirty seconds, 16 MB of output. The exit code never decides block or warn; the findings do.

Next to each script, `<name>/__fixtures__/pass/` must produce zero findings and every file in `__fixtures__/fail/` at least one. A script that fails its fixtures is never registered.

Where it bites: in strict mode a deterministic finding blocks (`rule_compliance: strict`; the default is `warn`), a heuristic finding warns and goes to review. Claude Code and Codex check before an edit lands (`PreToolUse`, deterministic scripts only, within a time budget) and again at the end of the turn (`Stop`, every script). Gemini records at turn end. Other hosts are advisory. In git, a lefthook pre-push job runs them through `npm run rules`. There is no CI, and paqad's own git and CI backstop only checks that rules were loaded and that evidence exists.

## Files

| Rule file                | What it holds                                                                                                                                                                                                                                                                                                                               |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `constitution.md`        | More code less AI, nothing new to learn, visible on the view, defaults never widen, build errors are sentences, the contract is the source of truth, standard library only in the runtime, no em dashes, change only what is asked, tests with every change, do not widen the slice, no `--no-verify`, shared tool config in its own commit |
| `naming-grammar.md`      | No suffixes, verb plus object, nouns for keys, kebab-case in `agent.yaml`, time verbs not strings, modifiers as verbs, mappings as functions                                                                                                                                                                                                |
| `security-by-default.md` | No keys in code, no open route in `entries/` outside the example, writes are written down, secrets only through the guard, fakes cannot reach anything, writes are operations, approvals bind the action, pure mappings, untrusted stays untrusted, no private key in the worker, driver discovery without execution                        |
| `code-shape.md`          | No comments inside code (doc comments above declarations only), file, function and line limits, one concept per file, no duplication, early return, no single-implementation abstractions, no driver imports, side effects behind seams                                                                                                     |
| `typescript.md`          | Strict compiler flags, no `any`, named exports (agent entry files excepted), `node:` and `.js` imports, exhaustive switches, handled promises, ESLint and Prettier at the root, `knip`, typecheck                                                                                                                                           |
| `go.md`                  | Standard library only, linters, no `tool` directive, no panic, `main` calls `run`, error wrapping and naming, owned goroutines, `log/slog`, HTTP timeouts, table tests, `testing/synctest`, `-race`                                                                                                                                         |
| `testing.md`             | 95% lines, branches and functions, `node:test` and `testing` only, test names as sentences, boundary mocks, faked time, the milestone test, benchmarks                                                                                                                                                                                      |
| `contract.md`            | Schema ids and dialect, closed objects, every enum value exampled and tested, exported lists equal the enums, event naming, gapless `seq`, plan version, deterministic compile                                                                                                                                                              |
| `framework-surface.md`   | `api.md`, defaults proven by tests, manifest only narrows, error catalogs, failure events, structured redacted logs, driver package naming and ids, ESM packages, no install scripts, new dependencies decided                                                                                                                              |
| `living-view.md`         | Drawn from the plan and events only, every kind and event handled, words with every status, keyboard access, explain mode from the plan                                                                                                                                                                                                     |
| `../react/*.md`          | The react family, for view code: components, state, styling, motion, accessibility, dependencies. Seven scripts enforce the checkable rules, and each rule says where it is enforced or that nothing runs it yet                                                                                                                            |
| `writing.md`             | No issue numbers, a README per package, the decision log, no "simply" or "compliant", claims tied to tests, compiling examples                                                                                                                                                                                                              |

`npm run rules` runs every registered script over the tracked tree and every script's pass and fail fixtures, and fails on any finding of any severity, with no baseline. The commands and its limits are in `docs/instructions/stack/README.md`.

Why each rule is here, and which proposed rules were left out because a Paqad stage or an existing rule already covers them, is in `docs/rules-review.md`.

The first scripts, validated with Paqad's own header parser and fixture runner. `rule-script-map.yml` lists every registered script:

| Script                                          | Rule                                                                                       | Kind                   |
| ----------------------------------------------- | ------------------------------------------------------------------------------------------ | ---------------------- |
| `constitution/001-no-em-dash.mjs`               | RL-3a5b, no em dashes anywhere                                                             | deterministic (blocks) |
| `naming-grammar/001-no-class-suffix.mjs`        | RL-36d9, no `Tool`, `Step`, `Agent`, `Service`... suffix on a class extending a base class | heuristic (warns)      |
| `naming-grammar/002-time-verbs-not-strings.mjs` | RL-c6bf, durations in a flow use the time verbs, never strings                             | deterministic (blocks) |

The react family's scripts live under `.paqad/scripts/rules/react/`:

| Script                                      | Rule    |
| ------------------------------------------- | ------- |
| `components/001-one-component-per-file.mjs` | RL-7e6c |
| `dependencies/001-allowlist-and-pins.mjs`   | RL-4af6 |
| `motion/001-motion-values-from-tokens.mjs`  | RL-f2d7 |
| `state/001-network-only-in-data.mjs`        | RL-80f5 |
| `styling/001-no-color-literals.mjs`         | RL-cc6b |
| `styling/002-style-prop-allowlist.mjs`      | RL-dd44 |
| `styling/003-imports-allowed.mjs`           | RL-2d58 |

Scripts to write once the code they check exists: a schema change ships with its example and test; no key-shaped strings in the tree; no bare `throw new Error` in the compiler; every plan step kind has a renderer in the view; every event name has a reducer case; no `process.env` or `fetch` in a `Tool` body.

## After onboarding

1. `npx paqad-ai onboard` at the repository root (or `/paqad:onboard` in Claude Code). Onboarding writes Paqad's own rule packs next to this folder and runs `rules compile`, which keeps the ids already embedded here.
2. Check the map: `docs/instructions/rules/rule-script-map.yml` should list RL-3a5b, RL-36d9 and RL-c6bf with the texts above. Should a four-character id have collided with a Paqad rule, the marker in the rule file is what counts; update the script header and output to match.
3. Register the three scripts. The map has one writer, so do not edit it by hand: run `generate rule scripts` in Claude Code (the `rule-script-generator` skill), which validates each script against its fixtures and registers it, or call the skill's `validate-script.mjs` and `register-script.mjs <project-root> <script-path> <rule-id> <kind> <scope>` directly, from `~/.paqad-ai/current/base/skills/rule-script-generator/scripts/`. The map then shows `fixtures_passed: true` for each.
4. Set `rule_compliance` to `strict` in `.paqad/configs/.config.policy` so deterministic findings block rather than warn.
5. Commit the map, the markers and the scripts.

Two things to know: `paqad-ai refresh --force` rewrites every rule file except the two maps, so keep this folder in git and restore it after a forced refresh; and a rule edited in place keeps its id but loses its scripts in the map until they are registered again. Two branches that each compiled conflict in the map and the lock: take one side of both, then run `paqad-ai rules compile` and commit. The details are in [the rules check](../../stack/README.md#the-rules-check).
