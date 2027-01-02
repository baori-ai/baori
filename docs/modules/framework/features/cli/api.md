# The CLI: commands

The bin is `packages/baori/bin/baori.js`. For what it does not do, see the [limits](business.md#limits). Every error is the catalog's sentence with exit code 1, and no stack trace: see the [error catalog](../../error-catalog.md).

## `baori --version` and `baori --help`

| Given                                    | Does                                                                                         |
| ---------------------------------------- | -------------------------------------------------------------------------------------------- |
| `baori --version` or `baori -v`          | Prints the version of the installed `baori` alone.                                           |
| `baori --help`, `baori -h`, `baori help` | Prints one line for each command: its name and a few words on what it does.                  |
| `baori <command> --help` or `-h`         | Prints how that command is used and does not start it, wherever the flag stands in the line. |

Each answer goes to standard output with exit code 0, and needs no project, no network and no setting. Words after a lone `--` belong to the command, so a `--help` there is not read. `baori version` is not a command.

The list leaves out three commands that only the Baori plugin runs: `hook:scrub` and `hook:app-guard`, which wait for the message of an AI tool, and `sandbox:check`, the check at the start of a session. For a person that check is `baori doctor`. Each of the three still answers its own `--help`.

With no command, or a word that is none, `baori` says so, points to `baori create` and `baori --help`, and exits 1 (`bad-command`). Below Node 26 every call, these too, is refused with the sentence on the Node version.

## `baori create [folder] --draft <file> | --example <name>`

Makes a new project and prints the next commands. The app lands in `agents/` under the folder.

| Given              | Does                                                                                                                                     |
| ------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| `--draft <file>`   | Checks the draft description and writes the project, by default under the current folder.                                                |
| `--example <name>` | Copies a shipped example into a new or empty folder, with no network call.                                                               |
| No flag            | In an earlier Baori project, adds its missing bundle file. Anywhere else it refuses, and names the `--example` command and the examples. |

`npm create baori` runs the same command with the same arguments. With no flag, outside an earlier Baori project, it makes the `support-triage` example, in the folder named or in a new folder `support-triage`. Put `--` before the flags: `npm create baori my-app -- --example support-triage`. Below Node 26 it refuses and writes nothing.

### In an existing repository

A repository with at least one commit keeps its own settings. There `baori create` adds only `.paqad/` and `agents/` at the top, and puts the Claude Code and Codex settings of the app inside `agents/`. Open `agents/` in your AI tool to work on the agent. In an empty folder, or one with a fresh `git init`, the settings stand at the top as before. Inside a Baori project `baori create` refuses and names the folder to work in.

- **A session at the top of the repository has none of the protection of the app settings:** no sandbox, no refusal of `git push`, no list of hosts and no hidden keys from Baori.
- **The app guard, a hook of the Baori plugin, keeps such a session out of `agents/`.** It refuses a file, search or shell call that names the app folder, and says which folder to open. It works only with the Baori plugin on and, in Codex, only after you approved its hooks. Without it nothing can block saved cases in a session at the top.
- **While a saved case exists, a search that also reads files git ignores is refused,** such as `grep -r` or `rg --no-ignore` over the whole repository, with the same search in a form that skips them. `rg`, `git grep` and a search in a folder of your own code pass. The forms it knows are a short list kept by hand.
- **A branch, a label or another name that is spelled like the folder passes.** You can create, switch to, compare, merge and push a branch called `agents` or `agents/new`, use `--branch`, `--label`, `--head`, `--base` and `--ref` of `gh`, give `-n agents` to `kubectl` or `helm`, run `make agents` and use `pytest -k agents`.
- **When a word of a git command can be a branch and a file, it counts as the file while there is one.** `git checkout agents`, `git log agents` and `git diff agents` are refused, since the folder is there. Write `git switch agents`, or put `--` after the branch: `git log agents --`. What stands after `--` is always a file, so `git checkout -- agents` is refused.
- **In every other program the bare word `agents` counts as the folder and the call is refused,** such as `docker build agents`, `kubectl get ns agents` or `terraform workspace select agents`, and so does a branch name given to a git alias of your own. Nothing is lost: run such a command in your own terminal.
- **The guard reads the words of a call and no more.** A script that opens files by itself is missed, and a miss leaves no record. A copy of the whole repository (`cp -R`, `tar`, `rsync`) is missed too.
- **`git clean -fdx` at the top of the repository passes the guard and deletes the saved cases and every file of the app that is not committed.** Git ignores the saved cases, so it cannot bring them back. Commit the app early, and add `-e agents` to the command to keep the whole folder.
- **A session opened in a folder below `agents/`** gets one sentence from the session check that names the right folder, and no refusal of the hook.
- **Codex counts as not protected at the top.** No dated try has shown yet that the hook runs there, and for Claude Code it is not proven either. The tries are in [the sandbox record](../../../../design/spike-s1-sandbox.md).

## `baori build`

Loads the project from the current directory and writes one `.baori/plans/<agent>.json` per agent.

| Flag             | Does                                                                                                              |
| ---------------- | ----------------------------------------------------------------------------------------------------------------- |
| `--agent <name>` | Builds that one agent and leaves the other plans in place. An unknown name gets `missing-manifest`.               |
| `--json`         | Prints the summary as one JSON object on stdout. On a failure stdout stays empty and the sentence goes to stderr. |

The summary is `{ "agents": [ { "name", "module", "steps", "warnings": [ { "file", "message" } ], "plan" } ] }`. `module` is `null` for an agent directly under `app/agents/`. `steps` counts every step of the plan, fallbacks and sub-agent steps included.

## `baori dev`

Runs the build, starts the worker and the guard, prints the block and streams both logs prefixed `guard:` and `worker:`.

| Flag              | Does                                                                                                                                                                                                                                                                                                      |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--port <number>` | Fixes the guard's port on `127.0.0.1`. A port number only, no host. `0`, the default, takes a free one. The worker always takes a free port.                                                                                                                                                              |
| `--live`          | Calls real models, tools staying on fakes. Stops before starting anything when a granted model connection is grey, naming it and its env key; prints each live model per name in fallback order and each run budget. Only the guard gets the key. See [models](../../../../instructions/models/README.md) |

The block holds, in this order: the view link as its first line, set apart by a blank line; the table of ways in, as `baori entries:list` prints it; the agents and their modules; a line saying the dev key is in use (under `--live` with live tools, an Operator key line instead, naming the key the guard needs); a line saying edits to `baori.config.ts`, `config/` or `entries/` apply once saved and edits under `app/` after `baori build`; the run API address, a command starting a run, which carries the dev key as a bearer, the event address with `<runId>`, the approvals address, a command answering an approval (its `by` is the first approver of `config/approvers.ts` when every approval of the agents has a slot for them, else `<approver>` with a line saying to use a name the approval lists in its open slots, or a placeholder naming that file when there is no approver), and one line about the living view.

Dev builds the project itself when `baori.config.ts` or a file in `config/` or `entries/` is saved. A line starting `Rebuilt:` says when the next run uses it. When the build changes a file the guard reads only at its start (approvers, connections, models, sign-in, store, tools), dev starts the guard again on the same address, and runs under way go on from their record. Under `--live` it does not: dev says to stop it and start it again, so every key is checked before anything goes live. A config that does not build is named, and the old plans and worker stay.

| Exit | When                                                                                                                            |
| ---- | ------------------------------------------------------------------------------------------------------------------------------- |
| 0    | SIGINT, SIGTERM or SIGHUP, at any point, a first `go build` in a clone included                                                 |
| 1    | A build error, a bad `samples.json`, a start that failed, or the guard or the worker stopping on its own, named in the sentence |

## `samples.json`

Optional, beside `agent.yaml`: a non-empty JSON array of inputs. The printed command uses the first sample of the first agent in sorted order that has a file. With no file anywhere, it names the first agent with `<input>` as a marked spot.

Dev checks the file's shape, not its inputs. A file that is no JSON or no non-empty array stops dev with `bad-samples`. A sample failing the agent's input schema does not: dev still boots and prints it, and the printed command gets a 400 whose `error` is `the input does not match the schema:` followed by each field.

## `baori explain <agent>`

Reads `.baori/plans/<agent>.json`, the plan the guard would load, and prints the plan's own sentences as one paragraph in flow order, exit 0. It compiles nothing and calls no model and no network. The sentences come from `explainSteps` in `@baori/contract/explain`, the one function the living view's explain mode uses too. A step with no title reads `A step with no sentence`.

| Exit | When                                                                                                                                                                                             |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 0    | The paragraph printed                                                                                                                                                                            |
| 1    | No built plan, naming `baori build` (`explain-no-plan`); an agent with no plan, naming the built ones (`explain-unknown-agent`); a plan file that does not parse, naming it (`explain-bad-plan`) |

## `baori story <run> --url <View link> [--out <file>]`

Saves one finished run on fakes as a story file: the living view's player, the run's plan and its events in one HTML file that opens offline with a double-click. `--url` is the View link `baori dev` printed. It writes `<agent>-story-<run>.html` in the working folder, or `--out`, and prints the file, its size in KB and that it opens offline.

| Exit | When                                                                                                                                                                                                                                                                                                                                                           |
| ---- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 0    | The file written                                                                                                                                                                                                                                                                                                                                               |
| 1    | No run or no `--url`, two runs or an unknown flag (`bad-flag`); nothing answers at the address (`story-no-guard`); a guard not on fakes (`story-not-fakes`); a run that called a real model (`story-real-model`); a run the guard does not have (`story-unknown-run`); a run not ended (`story-run-open`); a view with no story template (`story-no-template`) |

## `baori entries:list`

Builds the ways in from `entries/` and prints one row per route: kind, address, agent, module, auth and rate limit. `--json` prints the same rows as JSON for tools. It loads `baori.config.ts` first, so an address that needs config is judged with it. `baori dev` prints this table at startup, under the view link. The rules of `entries/` are on [the entries page](../../../../instructions/entries/README.md).

## `baori key:create`, `baori key:list`, `baori key:revoke`

| Command                                                        | Does                                                                                         |
| -------------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `baori key:create <name> --can <perm,...> [--expires <days>d]` | Makes a key, prints it once and keeps only its SHA-256 in `.baori/keys.json`                 |
| `baori key:list`                                               | Shows names, permissions and expiry, never a key or a hash. `--json` prints the same as JSON |
| `baori key:revoke <name>`                                      | Removes the key. The guard refuses it from its next call                                     |

## `baori key:presence [--out <file>]`

Reads the public key of this device from the installed Baori presence helper into `.baori/trust/presence-key.pem`, or the file `--out` names, which `baori deploy --presence-key` takes. It prints the key id, where the helper says the key sits and the next command. It makes, changes and replaces no key, and writes no other file.

- It asks the helper at its fixed location only: `/Library/Application Support/Baori/baori-presence-helper` on a Mac and `/usr/lib/baori/baori-presence-helper` on Linux. With `BAORI_PRESENCE_HELPER` set it stops.
- The same key already in the file is left as it is. A file with anything else is never written over.
- After a cancel, or 60 seconds with no answer, nothing is written and the command to run again is named. With no key yet it says how to make one.
- Baori cannot check where a key sits: the helper's word is recorded in the trust policy as `secure-enclave` or `hardware-key`. A test build of the helper, whose key is in software, is refused here, in a policy and for a signature.

The installed helper is refused when it, or a folder it is in, is not owned by root or can be written by others. `baori doctor` prints its sha256 beside the released one. It does not check the signature Apple puts on a program yet.

Permissions, the dev key and the refusals of `baori key:create` are on [the keys page](../../../../instructions/keys/README.md). Each refusal is a sentence of the [error catalog](../../error-catalog.md).

## `baori connections:accept <connection>`

Asks the MCP server of the one named connection for its tool list, shows what changed against `.baori/pinned/<connection>.json`, and writes the pinned file whole. It takes one connection name and no flag. With nothing changed it says so and writes nothing. A name that is no MCP connection stops it, with the MCP connections listed.

## `baori connections:record <connection> <tool> --input '<json>'`

Runs one call of a pinned MCP tool once, through the guard, and stores the answer in `.baori/pinned/<connection>.answers.json`. With no `--input` the input is `{}`. A tool not marked read is sent only after a yes at the terminal, asked for each call, and with no terminal it is refused. Before saving it prints the call and the answer and warns that the file is committed. It exits 0 when an answer was stored or the person said no, and 1 with a sentence otherwise.

## `baori make:connector <name> [--scope <scope>]`

Writes a new connector package from fixed templates into `connector-<name>/` under the working directory: `@baori/connector-<name>`, or `@<scope>/baori-connector-<name>` with `--scope`. A folder that is already there stops it and is not touched. The package passes the connector suite with one example tool.

These three are described on [the connectors page](../../../../instructions/connectors/README.md) and [the authoring page](../../../../instructions/connectors/authoring.md).

## `baori connect <connection> [--as <person>] [--console <address>] [--url <a running guard>] [--key <an operator key>]`

Asks the built guard for a personal sign-in address for the connection, prints it first, then waits up to ten minutes for the person to sign in, looking every two seconds. It prints a line naming the connection when they did, or the redirect page's own failure words. `--as` names the person of a connection that belongs to the end user, by the name of their key; without it on such a connection it is refused. `--console` is the guard's public address when it is not the default. While a guard runs and holds the project's store, it asks that guard instead, at `--url` or `http://127.0.0.1:4317` by default, with the operator key `--key` gives, or the dev key on fakes. The key is handed to the guard binary in its environment, never as an argument. It never reads the store or a token itself. See [the sign-in page](../../../../instructions/connectors/sign-in.md).

## `baori make:agent`, `make:step`, `make:tool`, `make:approval`, `make:notification` and `make:event`, each `<Name> [--module <module>]`

Each writes one class into the folder of its kind: `app/steps/`, `app/tools/`, `app/approvals/`, `app/notifications/` or `app/events/`, or the same folder under `app/<module>/`. The name is in PascalCase, says what the class does and is not the name of a Baori class. `make:agent` writes three files: the agent's class and `agent.yaml` in `agents/<name>/`, with risk high and no connection, and its first step, so the agent builds as written.

Every file builds and passes strict linting as written. The command names each file, then prints the flow line and the `agent.yaml` line that put it to use, then `npx baori build`. A name that ends in its own kind, such as `RefundAgent`, is written, and the command suggests the shorter one. It runs in the folder with `baori.config.ts`. A name that is taken, a bad name, a folder that is no project and a folder that a symbolic link takes outside the project are refused with nothing written.

## `baori make:memory <Name> [--module <module>] [--agent <agent>] [--subject <kind>]` and `baori make:knowledge <Name> [--module <module>] [--agent <agent>]`

Writes one class into the folder of its layer: `app/memory/` or `app/knowledge/` for the whole business, `app/<module>/memory/` or `app/<module>/knowledge/` for a module, and `app/<module>/agents/<agent>/` for one agent. The name is a noun for what is kept, such as `CustomerNotes` or `Policies`; a name ending in `Memory` or `Knowledge`, or the reserved `Conversation`, is refused. A memory gets a subject (`customer` unless `--subject` names another), a purpose sentence, `keepDays = 365` and a shape whose free text has a maximum length; a knowledge set gets a purpose and `from = 'knowledge/<name>'`. A file that is already there stops it and is not touched. It then prints the flow lines and the grant: a memory is recalled before the reply and remembered after it with `.orContinue()`, so a failed note never fails the reply.

## `baori make:channel <name> [--scope <scope>]` and `baori make:package <name> [--scope <scope>]`

`make:channel` writes a connector package into `connector-<name>/` whose one tool, `send-message`, is marked a write and says whom it addresses. It passes the connector suite as written. `make:package` writes a private npm package into `package-<name>/` with one step, its types and its test. `private` in its `package.json` keeps npm from publishing it, and the command publishes nothing. Both name each file and the next command. A folder that is there is never touched.

## `baori make:skill <name> [--module <module>]`

Writes `skills/<name>/SKILL.md` at version 1.0.0 into `app/<module>/`, or into `app/` with no module, and prints the `agent.yaml` line that names it. See [Skills](../../../../instructions/models/README.md#skills).

## Evals: `baori make:eval`, `baori eval:capture` and `baori test --evals`

An eval case is one YAML file in `evals/<agent>/`, or in the folder `evals.cases` of agent.yaml names: the agent, a summary, the input and what is expected. It is committed, so it holds made-up values only.

- `baori make:eval <agent>` writes the folder with a first case to fill in.
- `baori eval:capture <run id> --url <guard> [--key <key>]` turns a run that failed into a case. Every value the plan marks personal or secret is replaced wherever it stands, and so is what the scrub detectors find. A made-up value fits its field where the input schema says enough: its format, bounds, length, choices or examples. The command names each field it cannot fill, for you to fill in. The detectors know no names, so it also lists what to check before you commit. A run that is unknown, not failed, erased or captured before is refused and nothing changes.
- `baori test --evals [--agent <name>]` runs each case once on fakes. That checks the cases and the code; it is no score.
- `baori test --evals --live [--yes]` runs each case three times on the real models, tools staying on fakes. It first says the most it can spend, the run budget times the runs, and asks. An agent with no run budget is refused. The score is kept in `evals/scores.json`; commit it, so CI judges the same one.

The score is the share of cases that pass all three runs. A case passes when the run finishes, pauses for a person or refuses, as the case expects; the wording of an answer is not judged. An input the agent does not take is a broken case and no refusal: the command stops with `eval-input-refused` and names it. A plan the guard will not run, such as one that needs `BAORI_MEMORY_KEY`, is a project that is not set up and no refusal either: the command stops with `eval-run-not-started`, says what to correct and scores nothing. `baori gate` and `baori release` hold the score against `evals.reliability` in agent.yaml, else against the level of the agent's risk: 0.8 low, 0.9 medium, 0.95 high. They stop a release that scores under it, or whose runs cost over 20 percent more than those of the score before with no better score. An unknown cost stops nothing, and the next run is held against the last cost that was known.

Only a measured score stops a release. A score holds for the plan, the models, the prompts and the cases it was made on; when one changes, and when there are no cases, the agent reads "not measured", the release goes through and its receipt says `inconclusive` for the evals. A change inside a step's own code does not show in the plan, so measure again after one.

## `baori stub:publish [--force]`

Copies the template of every make command to `stubs/`, where each make command looks first. A template holds its words as `{{name}}`; a word its command does not have is refused with the words it can hold, and nothing is written. A second run writes what is missing, keeps a template you edited and names it. Only `--force` puts the built-in one back. `make:connector --from` and `--mcp` use a template only for the files they do not work out themselves.

## `baori release [--image] [--sign test|strict] [--env <name>] [--location <name>]`

Runs the local gate, builds, checks the release rules, signs through the chosen signer and writes the signed release bundle to `.baori/ship/<n>/`. It posts nothing: handing the bundle on is Egret's client's step. Without `--image` the bundle names the source and the server builds it in its sandbox; `--image` builds and signs the image on this machine instead. `--sign` picks the signer scope: `test` (the default) or `strict`.

With no `--env`, and with `--ci` too, the environment comes from `.baori/config/environments.json`: the checked out branch, or the tag when the checkout is on no branch, is matched to its route, and one line says where the release goes and why. A branch or tag no route matches, two branches that give one name, tags that lead to different environments, and a checkout on no branch and no tag are each refused before anything is built. A branch never leads to production. A tag may, and then a person still signs with `--sign strict`; `--ci` refuses it. A CI that checks out a commit and not a branch (GitLab does) names `--env`. A project with no environments file releases to `staging`, or to `production` with `--sign strict`, as before.

After `baori deploy` an environment serves on fakes until `BAORI_GUARD_MODE=live` is set in it; the section Live mode of its guide in `docs/drivers/` says how, and that a server has no way to set it yet.

The first trust policy `baori deploy` signs holds the test environments of that file, with their run limits, domains and systems. The server follows only the signed policy, so a later change to the file needs a new signed policy.

`--location <name>` sends the release to the location gate of that name on the connected server. A gate builds nothing: the release names the signed image `baori deploy --target aws` built, pushed and recorded in `.baori/releases/aws-<environment>.json`, the one now live, so run `baori deploy` after your last change. With no record nothing is built or sent. The location is inside the signed bytes, so the same upload is refused at any other location with `desired-other-location`; a release with no `--location` names none and is refused by every gate.

`baori release --ci` needs the protected CI secret `BAORI_RELEASE_LOCK_KEYS`, which holds the release lock keys, whenever it signs keyless or with the CI's stored key, and refuses in one sentence naming it and the page that describes it (`docs/modules/guard/features/cryptojob/api.md`) when it is missing. A CI with neither signs with the stored test key and needs no secret. A keyless release asks for the secret before it calls Sigstore, so it needs the secret even if an outage follows and the stored test key signs instead. A release signed with the test key has no locks: the one JSON line then holds `locks: "none"` and, in `locks_note`, the sentence `This release is signed with a test key, so it has no locks and no release.locks.json.` A keyless or stored-key release carries Baori's own two locks, ECDSA P-256 and ML-DSA-65, in `release.locks.json` beside the Sigstore or cosign signature, and the runtime pin refuses a release with only the Sigstore or cosign signature, one lock, or a lock from another key generation. The release keys change every 90 days.

## `baori policy:send --to https://<your runtime address>`

Puts the project's signed trust policy on the customer's own runtime and prints what it answered, or its refusal with the runtime's own code and sentence. It connects to the given address only (https, or http on a loopback address for a local test), never follows a redirect, and refuses to run when a CI variable is set: the policy goes from a person's machine.

## `baori case:add <file> [--made-up-of <case id>] [--host claude|codex|gemini]`

With `--made-up-of` it saves the committed made-up copy of a case, from any host and from a plain terminal. Without it the case is a real one, and `baori case:add` refuses every real case, whatever `--host` says: it names the tool `case_save` and `--made-up-of`.

A real case is saved only by the tool `case_save` of the Baori MCP server, in `.baori/cases/`, which is added to the project's `.gitignore` when missing. It needs three things, and the refusal names the one that failed:

1. The host is Claude Code or Codex, and a dated try has shown that the proof holds there. Each host has a switch in `hosts.ts`; both are closed today.
2. The host says beside the call which session it comes from. No argument, flag or case file can set this.
3. The scrub hook left a mark for that session under one hour ago. The hook renews the mark at each message it reads. It is an empty file in `~/.baori/scrub-marks`, named by a digest of the session id, and is removed after a day.

The saved case records the kind of proof, the time the hook last read a message and the host, and holds no session id. Baori writes this and the record of its scan itself and takes neither from the file. A case saved before has no recorded proof and works as before.

What this does and does not show:

- A mark proves that the hook read a message of this session in the last hour. It does not prove that messages sent before the hooks were approved were scanned.
- A person can no longer save a real case from a plain terminal: it has no session.
- With no sandbox a command could forge a mark, and a command that can write in `.baori/cases/` can write a case file itself. The proof in a case is a record and no signature.
- The session id is matched with the mark and is no secret.
- Shown by the tries of 1 January 2027 on the Codex command line: a call carries the session id beside its arguments, and a command in the sandbox cannot write to `~/.baori`. With hooks that are not approved, the message reached the AI.
- Still open: that a message is stopped in Codex with the hooks approved, that the id of the call is the id of the hook, that the hook can write to `~/.baori`, and everything in Claude Code. Until this is shown, real cases are refused from both and a made-up case is asked for.

## `baori erase case <case id> [--yes]`

Removes the case, its made-up copy and case test, every test, eval, fixture and local receipt naming it, and its freeze entry, then says what it removed and lists any other file that still names the case. It never prints what a file holds and does not touch git history. Signed release bundles keep the case id and fingerprint, never the content. With a terminal it asks first; without one it needs `--yes`. Nothing naming the case stops it with `case-not-found`.

## `baori crypto [--url <a running guard>]`

Shows what protects this server, in plain words: the suite version, the floor and the floor in use, each crypto job and its algorithm, older algorithms still accepted and their end dates, the vendor schemes, the key store, each key by id with its next change date (or "overdue, was due"), the re-lock sweep, how many stored records carry a single customer lock, and for each connection what TLS was agreed, such as "TLS 1.3, post-quantum (X25519MLKEM768)" or, for a vendor, "TLS 1.2, no post-quantum"; a connection not used yet reads "not yet seen". It says "no spare yet" for the spare signature, because Go has no SLH-DSA yet. It reads one `GET /api/crypto` from the guard named by `--url` or `BAORI_GUARD_URL`, sends nothing and writes nothing, and never prints key material. The living view's Crypto page shows the same report.

## `baori crypto:export-keys --name <file name> [--url <a running guard>] [--key <an operator key>]`

Exports this server's keys to a new file, for a move to another server. You give only a file name, such as `keys-2026-12-08.json`: a letter or digit, then up to 127 letters, digits, dots, underscores or hyphens, not ending in a dot. A name with a folder in it, `..` or an absolute path is refused before anything is sent. The guard writes the file only into its own exports folder, `crypto/exports/` beside its store file (made owner-only when missing), never anywhere else, and the command prints the full path it wrote. It asks for your presence on a strict key every run, and the signed statement names the file name, so it cannot be used for another name. The guard refuses a name that already exists in the folder, writes an owner-only (0600) file, and the command logs who exported, when, and the key ids only (to `.baori/crypto-export.log`). A declined or timed-out presence check sends nothing. A guard on `--store memory` has no store file, so no exports folder, and refuses the export.

## `baori doctor [--json] [--fakes] [--console <address>] [--url <a running guard>] [--key <an operator key>]`

Shows each connection green or grey with its fix, then the store, the tools a live run calls, the sign-ins and the webhooks. While a guard runs it holds the store, so doctor asks that guard for the sign-ins.

| Flag                  | Does                                                                                                                                                           |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `--json`              | Prints the report as one JSON object.                                                                                                                          |
| `--fakes`             | Reports for fakes only, and exits 0.                                                                                                                           |
| `--console <address>` | The guard's public address, for the webhooks and the crypto warnings.                                                                                          |
| `--url <address>`     | Where the running guard answers, as `baori dev` printed it. With no `--url`, doctor reads `BAORI_GUARD_URL`, and with neither it asks `http://127.0.0.1:4317`. |
| `--key <key>`         | An operator key of that guard. A guard on fakes needs none.                                                                                                    |
| `--help`              | Prints the flags.                                                                                                                                              |

When the guard does not answer, or refuses the key, one grey row under `Sign-ins:` says why and what to do, and the rest of the report still prints. No output holds the key, or a user or password written in an address.

## Crypto warnings in `baori doctor`

After its usual checks `baori doctor` prints crypto warnings, each one sentence naming the fix: this Node cannot make ML-DSA-65 signatures; an older algorithm reaches its end date within 30 days; a key change is overdue; and the key folder sits on the container's own writable layer, so the keys would be lost when the container is replaced. Read from a running guard with `--console <address>`. With `--json` the warnings go to stderr. The exit code does not change.
