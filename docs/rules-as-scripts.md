# Rules as scripts: Paqad's mechanics and Baori's first rules (2 Nov 2026)

Everything about Paqad below was read from the paqad-ai source and its own onboarded state, not from its docs alone. Where the docs and the code disagree, the code is reported.

## 1. Why this matters for Baori

Baori's goals (more code less AI, nothing new to learn, security invisible, no em dashes, a naming grammar that reads like a sentence) only hold if they are enforced where the code is written, not remembered. Paqad turns a sentence in markdown into a Node script that runs before an edit lands and again at the end of every turn. A rule that can be made deterministic blocks; one that can only be heuristic warns; one that cannot be checked by code is read and followed. So the job is to write Baori's rules as sentences that a script can check, and ship the scripts with them.

## 2. How Paqad handles rules (verified)

**A rule is a markdown bullet.** Every `-` or `*` bullet outside a code fence in `docs/instructions/rules/**/*.md` is a rule. `paqad-ai rules compile` appends `<!-- @rule RL-xxxx -->` to each bullet. The id is the first four hex characters of `sha256("<relative file path>\0<bullet text>")`, growing on collision. Once embedded, the id stays even if the text is edited. Two per-file directives exist: `<!-- trigger: glob -->` (which files the rule applies to, default everything) and `<!-- gate: flag -->`.

**The map is the ledger.** `docs/instructions/rules/rule-script-map.yml` holds one entry per rule: `id, source, text, text_hash, verifiability {kind: deterministic | heuristic | unverifiable, reason}, enforced_by [], scripts []`. Each script entry has `path, kind, runtime: node, scope, last_validated_at, fixtures_passed`. The map has a single writer (`apply.ts`) that snapshots to `.paqad/scripts/rules/.history/` and records a digest in `.paqad/capability-lock.json`, so a hand-edited map or script is caught as tampering. Paqad on itself today: 403 rules (20 deterministic, 269 heuristic, 114 unverifiable), 128 script bindings.

**Compile does not write scripts.** `rules compile` embeds ids and rebuilds the map, keeping existing scripts only where the rule text hash is unchanged. Onboarding runs it automatically. The scripts themselves are written by the LLM through three skills: `rule-analyzer` ("analyze rules") classifies each rule; `rule-script-generator` ("generate rule scripts") writes the `.mjs` files with fixtures, validates and registers them; `rule-script-reconciler` reports drift (rule added, edited, removed, script stale, fixture fail, cache invalid, conflict).

**The script contract.** Node ESM `.mjs` only, no shell. Path: `.paqad/scripts/rules/<mirror of the rule path>/<rule-file>/NNN-name.mjs`, fixtures at `NNN-name/__fixtures__/{pass,fail}/`. Header comments: `rule_id` (`^RL-[0-9a-f]{4,}$`), `source`, `kind`, `scope` (`changed-files` or `whole-tree`; `git-diff` and `git-history` are accepted by the schema but treated as whole tree), `runtime: node`, optional `per_file: true`, `requires`. The engine spawns `node <script>` with `{ projectRoot, files }` on stdin and parses `{ rule_id, kind, findings: [{ file, line, message, severity }] }` from stdout; severity is one of critical, blocker, high, medium, low, nit, info. Thirty second timeout, 16 MB output cap. The exit code never decides block or warn.

**Fixtures decide acceptance.** Pass fixtures must give zero findings, fail fixtures at least one, two to four synthetic files each, never copied from real code. A rejected script is never registered. An over-flagging guard then runs the script across the existing tree (thresholds 5% of files for deterministic, 20% for heuristic) and raises a decision pause if exceeded.

**Where it bites.** Mode is `off`, `warn` (default) or `strict`, set by `rule_compliance` in `.paqad/configs/.config.*`; local settings can only raise it. Blocking is `strict && deterministic findings > 0`. Heuristic findings never block, they go to review.

| Host                                                                         | Hook                                                                    | Enforcement                                                                                                                                                                                                                                                                                        |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code                                                                  | `.claude/settings.json`: PreToolUse on Edit/Write/NotebookEdit and Stop | Before the edit lands (deterministic changed-file scripts only, within a 6 s budget; if the budget runs out the edit proceeds and the check is forced at turn end) and at turn end (every script). Block exits 2 with findings on stderr. "Allow once" is recorded with `paqad-ai rules override`. |
| Codex                                                                        | `.codex/hooks.json`: PreToolUse on `apply_patch` and Stop               | Same two seams.                                                                                                                                                                                                                                                                                    |
| Gemini CLI                                                                   | `.gemini/settings.json`: AfterAgent                                     | Record only, cannot block.                                                                                                                                                                                                                                                                         |
| Cursor, Windsurf, Continue, Copilot, Junie, Aider, Antigravity, AI Assistant | none                                                                    | Advisory.                                                                                                                                                                                                                                                                                          |

Git hooks and CI do not run rule scripts today. The git and CI backstop only checks that `rules load` was recorded for the change and that evidence exists. The workflow step `rule-script-runner` runs the scripts during feature-development checks, and `import 'paqad-ai/rule-scripts'` exposes the runner for anything else.

**Two gaps worth knowing.** Custom or project packs (`.paqad/packs`, `~/.paqad/packs`) are detected but their `rules/` folders are never resolved; only built-in packs ship rules. Rule files placed directly under `docs/instructions/rules/` are scanned and enforced, but `paqad-ai refresh --force` deletes every rule file except the two maps, so project rule files must live in git and be restored after a forced refresh. Seventeen scripts in Paqad's own tree are on disk but not in its map and never run.

## 3. Baori's rules (in the repo, commit cb0c534)

`docs/instructions/rules/baori/`, each bullet carrying its minted id so compile keeps it:

- `constitution.md` (12 rules, RL-8808 to RL-a00e): more code less AI; nothing new to learn beyond step, agent and `agent.yaml`; every piece visible on the view; defaults never widen; every build error is a sentence via `BuildError`; the contract is the source of truth and `types.ts` is generated; a hand-written plan equals the compiled plan; Go standard library only; no em dashes; change only what the request requires; a test with every behaviour change; do not widen the first slice.
- `naming-grammar.md` (9 rules, RL-36d9 to RL-1e8e): no suffixes on classes extending a base class; verb plus object for steps; nouns for agents; decisions for approvals; nouns for keys; kebab-case in `agent.yaml`; time verbs not duration strings; modifiers as verbs; mappings as functions.
- `security-by-default.md` (10 rules, RL-cdbf to RL-66f3): no keys in code; writes are written down with `access = 'write'`; secrets only through the guard; fakes mode cannot reach anything; writes are operations with minted ids; approvals bind the whole action; build-time mappings are pure; untrusted stays untrusted; the worker holds no private key; drivers discovered from metadata only.

Three scripts at `.paqad/scripts/rules/baori/`, each with pass and fail fixtures, validated with Paqad's own `parseScriptHeader` and `runFixtures` (headers ok, 2 pass and 2 fail fixtures each):

| Script                                          | Rule    | Kind                  |
| ----------------------------------------------- | ------- | --------------------- |
| `constitution/001-no-em-dash.mjs`               | RL-3a5b | deterministic, blocks |
| `naming-grammar/001-no-class-suffix.mjs`        | RL-36d9 | heuristic, warns      |
| `naming-grammar/002-time-verbs-not-strings.mjs` | RL-c6bf | deterministic, blocks |

Next scripts, once the code they check exists: no provider SDK import or model call under `packages/` and `runtime/`; a schema change ships with example and test; `types.ts` generated not edited; `runtime/go.mod` has no requires; no key-shaped strings; no bare `throw new Error` in the compiler; every plan step kind has a view renderer; every event name has a reducer case; no `process.env` or `fetch` in a `Tool` body.

## 4. Steps on Haider's machine

1. `git clone https://github.com/baori-ai/baori && cd baori && npm install`.
2. Install Go 1.27 (or 1.26) and set `go 1.26` in `runtime/go.mod`; the sandbox could not reach the module proxy so this was left for the machine.
3. `npx paqad-ai onboard` at the repository root (or `/paqad:onboard` in Claude Code). Onboarding writes Paqad's rule packs next to `docs/instructions/rules/baori/` and runs `rules compile`.
4. Check `docs/instructions/rules/rule-script-map.yml` lists RL-3a5b, RL-36d9 and RL-c6bf. If a four-character id collided with a Paqad rule, the marker in the rule file wins; align the script header and output.
5. Register the scripts: say `generate rule scripts` in Claude Code, or run the `rule-script-generator` skill's `validate-script.mjs <script>` then `register-script.mjs <project-root> <script-path> <rule-id> <kind> <scope>`. Never edit the map by hand.
6. Set `rule_compliance: strict` in `.paqad/configs/.config.policy`.
7. Commit the map, the markers and the scripts.

From then on every edit in Claude Code or Codex is checked against the deterministic Baori rules before it lands, and all of them at the end of the turn.

## 5. Not yet done

- Veros-ai/webapp could not be read: the Claude GitHub app is not installed on that organisation.
- The framework pack: rules for projects built _with_ Baori (not Baori itself) would be a Paqad stack pack, but custom packs do not contribute rules today, so that needs either a built-in Paqad pack or rule files shipped by `baori init` into `docs/instructions/rules/`.
