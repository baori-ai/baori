# The framework (SDK and CLI)

**State:** built (step classes, flow builder, compiler, the worker in `baori/worker` and the fakes in `baori/testing`). The [CLI](../features/cli/business.md) is built, including `baori release` and the case commands; driver discovery is still planned. **Package:** `baori`. API: [api.md](../../../../packages/baori/api.md); errors: [error catalog](../error-catalog.md).

## What it will be for

What developers write agents with. A developer learns three things: a step, an agent and `agent.yaml`. Steps are short classes (`Tool`, `AiStep`, `CodeStep`, `Approval`, `Notification`, `Event`); an agent is a class whose `flow()` reads like a paragraph. The framework guesses the obvious (keys, wiring, labels), checks the guess at build time, and asks with a sentence only when the guess is not safe.

The `baori` command builds agents into plans, runs the dev loop and explains a flow in plain words.

`baori/deploy` exports the server set-up (`setUpServer(options, runner)`) for a caller outside this repository, such as Egret: the runtime install or update and the first trust policy, with the Go deploy program passed in as a required runner. The `baori deploy` command is a thin adapter over it. See [api.md](../../../../packages/baori/api.md). The MCP tool standard no longer lives in `@baori/mcp`; it comes from `@baori/contract/mcp-standard`.

## What the manifest already fixes

| Item           | Value                                                                                                      |
| -------------- | ---------------------------------------------------------------------------------------------------------- |
| Entry points   | `baori` (main), `baori/testing` (fakes), `baori/worker` (`startWorker`) and `baori/deploy` (`setUpServer`) |
| CLI            | `bin/baori.js`                                                                                             |
| Depends on     | `@baori/contract`, `@standard-schema/spec`, `yaml`                                                         |
| Schema library | `zod` 4.2 or later as an optional peer; any Standard Schema library works                                  |
| Tests          | `tsx --test test/*.test.ts`                                                                                |

## Memory and knowledge

What the source page `docs/design/memory-and-knowledge.md` gives the framework, run 1:

- `Memory` and `Knowledge` (`src/memory`, `src/knowledge`), classes named as a noun for what is kept, each with a required `purpose` sentence. A memory has `subject`, `shape`, `keepDays` and `maxKb`; a knowledge set has `from` (a folder, `folder(...)` or `source(connection, location)`), `dataClass` and `maxKb`.
- The flow lines `recall`, `remember`, `forget` and `search`, with `about`, `with`, `increment`, `append` and `for`, compiled into the plan's `memory` and `knowledge` steps (`src/compile/memory`). The build checks the grants in `agent.yaml`, keeps the accepted shape and refuses a rename or retype, and refuses an `.about()` that reads untrusted input.
- `baori make:memory`, `baori make:knowledge`, `baori subject:show`, `baori subject:erase` and `baori subject:correct` (`src/cli`); the subject commands need a key holding `personal-data`.
- The make commands (`src/cli/make`): one for each kind of class, `make:connector`, `make:channel`, `make:package`, `make:skill`, `make:eval`, and `stub:publish` for a project's own templates.
- Skills (`src/models/skill`): the build puts the text of the versioned skill an AI step names before its prompt.
- The fakes and assertions in `baori/testing` (`Memory.fake`, `Knowledge.fake` and their `assert...` calls).
- The worker only maps: it computes `.about()`, `.with()` and `.for()` and never holds the memory key or the tenant.

## Saying it is an AI agent

- An agent tells people "This is an AI agent, not a person." unless `agent.yaml` turns it off with `compliance.interactsWithPeople: false`, or with `aiDisclosure: false`, which the plan keeps as a warning. Unset is on, with a `notice:` line. The build writes what it settled in `manifest.disclosure` of the plan, and the guard says it.
- `disclosure: { en: '...', nl: '...' }` in `baori.config.ts` rewords it, one sentence per language, all of them said in that order. A blank one, one over 300 characters or more than 1000 characters together stops the build with `config-bad-disclosure`.
- A message that fits its tool alone and is too long with the sentence fails its step before a person is asked to approve it, and the error names the sentence, the length and the limit.
- The build names each write step whose message it cannot tell, such as a tool of your own, and gives the sentence to start it with.
- `compliance.markOutput` does nothing yet, and the build says so.

## Deadlines

- `baori.config.ts` takes a `deadlines` block: `modelCallback` (default 30m), `modelBatch` (24h), `slowTool` (1h, for a slow tool line with no within) and `webhook` (24h), plus `approval` with `within`, `remindAfter`, `remindAgainAfter` and `escalateAfter`. A value that is not a duration stops the build with `config-bad-deadline`. The model and webhook kinds are checked only until the guard waits on them (B10).
- An approval whose line and `agent.yaml` entry declare no timing takes 7d, reminders at 1d and 3d and escalation at 5d to `owner.person`, or no escalation without one. The build prints a `notice:` line on stderr naming it, and its title ends "within 7 days".
- `remindAgainAfter` is the second reminder in `plan.json` and `agent.yaml`, allowed only beside `remindAfter`.

## Planned scope in the first slice

From `docs/requirements.md` section 14, step 2 and step 3:

- Base classes and the flow builder with every first-slice modifier.
- The conventions (keys from class names, wiring by name, derived gate labels).
- The recording proxy that records each step's `reads` at build time.
- Driver discovery from installed `package.json` metadata, never by importing a driver.
- The compiler. Done when the refund classes compile to `packages/contract/examples/refund/plan.json`.
- The worker (mappings, conditions, tool bodies) and the fakes registry.
- `baori dev`, `baori build`, `baori explain`.

## Rules that will govern it

- Every build error is a `BuildError` with a sentence that says the fix (RL-6d9c).
- The naming grammar: no suffixes on step classes, verb plus object, time verbs in flows (`docs/instructions/rules/baori/naming-grammar.md`).
- The framework never calls a model (RL-8808).

## Typecheck

Has a `tsconfig.json` in the root project references, so `npm run typecheck` covers it.

Features are added to the module map as the code arrives.

The `Knowledge` class, `entry.schedule(Policies)` and `baori knowledge:sync` are described with their module: see [knowledge](../../knowledge/index/summary.md).

## Cases, the scrub hook and release

- **The case file.** `baori case:add <file>` saves a real example as `.baori/cases/<id>.yaml` (git-ignored, mode 0600) after the scanner has checked every word of it, and the made-up copy under `tests/cases/`. A real case is saved only through the MCP tool `case_save` with proof that the scrub hook read a message of the session in the last hour; `baori case:add` refuses every real case. Both host switches are closed until a dated try shows the proof, so a made-up case is asked for today. `baori erase case <id>` removes the case and every file that names it on the laptop.
- **The scrub hook** (`src/scrub`, `src/cli/hook`) blocks a prompt that holds emails, phone numbers, bank and card numbers, addresses, dates, network addresses, order or account numbers or national ids, with a friendly sentence that never repeats the prompt. The Baori plugin wires it in.
- **The evals.** `src/case-test/evals` reads the cases of `evals/<agent>/`, measures them, keeps `evals/scores.json` and gives the gate its verdict; `baori eval:capture` writes a scrubbed case from a failed run. See [the commands](../features/cli/api.md#evals-baori-makeeval-baori-evalcapture-and-baori-test---evals).
- **The frozen case test.** `baori test --freeze <case id>` freezes the case and its case test in `.baori/frozen.json` (committed), and `baori test` runs them with the `baori-attacks` library through the guard on fakes. `baori test --scale` is unchanged.
- **Release.** `baori release` runs the local gate and writes the signed release bundle to `.baori/ship/<n>/` and posts nothing. It signs with the project's silent test key (kept in the user's own config folder, never in the project) or, for a strict environment, through the presence helper found at a fixed install path or `BAORI_PRESENCE_HELPER`. The source goes in as a git archive with the lockfile digest, and the authors as person ids through `.baori/people.json`. `--env` picks the environment. With a connected server (`.baori/local/connected-server.json`) it also sends the source, the desired state and, when the server's is older, the trusted root on the signed runtime road; every road reply carries `baori-policy-digest`, which the CLI compares. Road failures have `road-*` codes (`road-no-server`, `road-not-https`, `road-redirect`, `road-timeout`, `road-refused`, `road-half-sent`, `road-policy-mismatch`, `road-no-earlier-release`). `baori ship` is gone, and `baori deploy` no longer takes `--image`, `--payload`, `--signature` or `--rollback`: they are plain unknown commands and options (AF-D164). `baori rollback` asks for one Touch ID and asks the server to run an earlier approved release. Signing lives in `@baori/signer` (`packages/signer`), which also builds the trust policy; the local MCP is `packages/mcp` ({C}).
- **`baori policy:send --to <address>`** sends the signed trust policy from `.baori/trust/` straight to the server; it refuses to run in CI and refuses an address that is not https (loopback excepted).
- The laptop's refusals are in the [error catalog](../error-catalog.md); the seams are in `src/seams`.

## The scale test

`baori test --scale` builds the project and the guard, starts the worker, and for each `scale/<agent>.json` of the project (`input`, the run input, and `tickets`, the answer each slow step's ticket is given early, by step id) runs `guard scale` on the agent's fakes with pages of 2 items. It prints a line per acceptance test, `<agent>: acceptance <n> pass|fail|skipped: <reason>`, then each warning, then the acceptance tests that need more than one server as skipped with their reason (13, the deploy to an Egret-created setup; 19, the Data API over Aurora). It exits 1 when any test fails, never for a warning. A plain `baori test` is refused with a sentence naming `--scale` (D-01M7SRYD0EPEVCTNK33ZSWFKMG).

## Egret free from Baori's side (change 01M8DZFD8RPKMQGFRDA1JAXWTV, 27 November 2026)

- **`baori deploy --to <runtime>`** installs or updates the runtime and enrols the first trust policy, built by `@baori/signer` with a random person id and signed once with `--presence-key`. A rerun reuses the held policy. It takes no release input; `--key`, `--image`, `--payload` and `--signature` are unknown options. The old `src/cli/ship` helpers moved under `src/cli/deploy` and `src/cli/build/image`.
- **`baori pull <digest>`** asks for one Touch ID and marks a release pulled. `baori rollback` signs `expires_at` and `serving_release_digest`, and never offers or accepts a pulled release. The server refuses a desired state naming a pulled release with `desired-release-pulled`, and a pull signed while another release served with `pull-not-serving`.
- **`baori logs --env <name>`** reads the server's run log, signed, and labels outside text.
- **`baori policy:remove-limits --to <runtime>`** sends the ready-made "remove plan limits" change; the server confirms it on its widening page.
- **`baori release --ci`** signs keyless through Fulcio and Rekor with the CI's OIDC token (GitHub or GitLab), with Baori's own client in `src/release/keyless`. It refuses production and any prompt, and falls back to the stored test key with a JSON note only when Sigstore cannot be reached. **`baori gate`** runs headless and prints one JSON line.
- **`.egret/`.** Every read goes through `src/egret-folder/read.ts`. No command fails when the folder disappears, and an ignored `.egret/cache.json` never counts.
- **The local MCP** (`packages/mcp`) has a `run_log` tool. A production release, a rollback and a production `run_log` never sign; they answer the command a person types.
