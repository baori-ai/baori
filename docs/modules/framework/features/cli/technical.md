# The CLI: technical

`src/cli/main.ts` imports the compile resolve hook first, since project files import each other as `.js`, then dispatches on `node:util` `parseArgs`. `bin/baori.js` checks that `dist` exists and the Node floor before it loads anything else: `src/cli/floor.ts` imports nothing, so an older Node still parses it. The floor's table is proven by a unit test, and the tests only run on the installed Node 25.8, so type stripping and the resolve hook on 25.0 to 25.7 are unproven.

Imports point one way: `cli/` calls `project/`, `compile/` and `worker/`, and none of those imports `cli/`.

## Story

`src/cli/story/` holds `baori story`. `story-read.ts` reads, with the dev key, `/api/agents` (refusing a guard not on fakes), `/api/runs` (refusing an unknown run, or one still running, waiting, parked or with a pending approval), `/api/runs/{id}` for the plan and the run's stored events, read frame by frame until its last event, since the guard keeps the stream open. `story-command.ts` takes the view's template from `@baori/view/static/assets/story.html` through `viewBundle`, fills its slot with the run as the view's Save the story does, every `<` escaped, and writes `{agent}-story-{run}.html` in the working folder or `--out`. `baori dev` picks its port at random and records it nowhere, so the command takes the View link it printed.

## Build

A full build compiles every agent in sorted order first and writes only when all pass, so one failure leaves `.baori/plans` as it was. Each plan is written to a temporary name and renamed, which replaces a link in its place and never follows it, and a plans folder that is itself a link is refused. A full build removes a stale plan, since the guard loads every `.json` in that folder; `--agent` does not. The same sources give the same bytes, and no absolute path enters a plan.

Declared-but-unused warnings come from `compileWithWarnings`, beside `compileAgent`: a tool, step or agent in `agent.yaml` that the plan never uses. A tool used only inside an inlined sub-agent counts as used. The compiled root plan carries its agent's promise in `manifest`; an inlined sub-agent's plan never carries one, and `owner.alerts` is never copied. Driver discovery, `readsPartial` and the output-growth note are not built: [TD-01M6PS24814ETGHPAQYT41T2W4](../../../../instructions/tech-debt/TD-01M6PS24814ETGHPAQYT41T2W4.md).

Building a project runs its code in the calling process with the person's whole environment ([TD-01M6P8HK8NS9AJ1KWYABX375E9](../../../../instructions/tech-debt/TD-01M6P8HK8NS9AJ1KWYABX375E9.md)). Sealing that is a separate change.

## Configuration

`config/*.ts` load once per build in a sealed child, the way `entries/` does, with `env()` open there only. `src/compile/config/` compiles the connections and the key names; `src/cli/build/config-files.ts` writes `.baori/connections.json`, `.baori/config.d.ts` and `.env.example`, each only when its text changed. `checkEnvIgnored` stops the build before anything runs when a `.env` exists that the project's `.gitignore` does not list. The page for developers is [connections and config](../../../../instructions/connections/README.md).

`baori.config.ts` may declare `deliveries: { <name>: { url, secret } }`, the addresses a caller can name in `Baori-Deliver-To` to have a run's outcome posted (see [the guard's deliveries](../../../guard/features/guard-command/technical.md#deliveries)). `src/compile/entries/deliveries.ts` checks them in `compileEntries`, so `baori build` and `baori entries:list` both refuse a bad one, and writes them sorted by name into the `deliveries` block of `.baori/entries.json`, the secret as its NAME only. A project with no deliveries emits no key, so its entries.json is byte-identical to before. The url must be `https` with no credentials, the name lowercase letters, digits and hyphens, the secret an env key name that does not start with `BAORI_` and is not shared by two addresses; each refusal has its own code (`delivery-bad-block`, `delivery-bad-name`, `delivery-bad-url`, `delivery-url-credentials`, `delivery-secret-value`, `delivery-duplicate`, `delivery-secret-reserved`, `delivery-secret-shared`, see the [error catalog](../../error-catalog.md)).

## Deploy to AWS

`baori deploy --target aws` needs `--sign-key <cosign private key file>` (the `.pub` beside it is passed on as `--image-key`; `--target server` refuses `--sign-key`) and `BAORI_AWS_BASE_IMAGE`, the customer's ECR repository. In order, `src/cli/deploy/aws-image.ts` and its siblings check docker, cosign, the key and the setting (`aws-prereq.ts`, `deploy-prerequisite`), ask the Go half for the pin (`--print-pin`, which runs VerifyAccess first), build the agent image FROM the pin (`src/cli/build/image/build-image.ts`, staging only `.baori/plans`, entries, tools, store and connections, never `.env*`, with the staged files set to 0644 and folders to 0755 whatever the process umask, so the guard user in the image can read them, refusing extra fields with `deploy-image-fields` and any symbolic link under `.baori` with `deploy-image-link`), push it (`--push`), sign the pushed digest with the runtime digest bound, and deploy it (`--image`, `--image-payload`, `--image-signature`, `--image-key`). The temporary payload and signature are removed afterwards and on SIGINT or SIGTERM. Output and errors are scrubbed of credentials, key text and registry auth (`aws-redact.ts`). The flow and the rights are in [the AWS driver](../../../../drivers/aws.md#the-project-agent-image).

## Doctor

`baori doctor [--json] [--fakes]`. `src/cli/doctor/doctor-report.ts` reads `.baori/connections.json` and the grants in `.baori/plans/*.json`, both checked against the contract, and the env key names from `environmentKeys` in `src/config.ts`, the one place a value is read: the process environment over `.env`, an empty value counting as none. `connectionHealth` gives each connection green or grey with what is missing and one fix line. The table, `--json` (`{ doctor: 1, mode, ready, connections }`) and the exit code come from that one report: 1 when a granted connection is grey in live mode, else 0, and always 0 with `--fakes`. `baori dev` prints the same table after its build through `printDoctor`, on fakes.

## Live connector tools

`.baori/connections.json` carries a connection's `live` policy (`timeout`, `retries`, `maxAnswer`, `ports`, `idempotencyHeader`) as `src/compile/config/live-policy.ts` checked it; only an `openapi` or connector package connection takes one, and a value out of bounds stops the build naming the connection. `.baori/tools.json` gives each API description and package tool its `request` block, outside the tool's hash, and `connection.server` comes from the description's first https server.

`dev.liveTools` in `baori.config.ts` is the setting that lets `baori dev --live` call connector tools live: `liveStart` in `src/cli/dev/live.ts` then passes `--mode live`, requires every granted connection green and prints the guard's answer for each granted tool. Without it `dev --live` keeps the tools on fakes.

Acme Shop's `zendesk-tickets` connection is a connector package connection of driver `zendesk`: `site` `acme-shop.zendesk.com` and `clientId` and `clientSecret` through `env('ZENDESK_CLIENT_ID')` and `env('ZENDESK_CLIENT_SECRET')`, so `.env.example` gains those two keys and `baori doctor` shows them grey until set. A package option such as Zendesk's `statuses` is a plain setting on the connection, never read through `env()`: `src/connectors/package/package-options.ts` narrows the named tool field's enum to the listed values, or to the option's default, and an empty list or an unknown value stops the build with `connection-bad-setting` naming the connection and the value. See [Zendesk tickets](../../../connectors/features/zendesk/api.md).

`baori doctor` prints `Tools, as the guard calls them in a live run:` and one line per granted tool, `● live-callable <tool> (reaches <hosts>)` or `○ not live-callable <tool>: <reason>`, read from `guard tools` (`src/cli/doctor/doctor-tools.ts`), and a connector connection's note reads `ready, and baori doctor lists which of its tools a live run calls`. The user guide is [Running connectors live](../../../../instructions/connectors/live.md).

## Dev

`src/cli/guard-process.ts` alone finds, builds and spawns the guard, so later packaging can replace that one file. It runs `go build` with its working directory at the `runtime` folder beside the package, into a private `mkdtemp` folder, then spawns the binary directly. That folder counts only when its `go.mod` declares `module github.com/baori-ai/baori/runtime`, since from a real install the same path lands on the project's own `runtime/`; any other stops with `runtime-missing`. What runs as the guard is never decided by the current directory or a shared temp path. The first build's silence is why dev prints a line first, and it spends part of step 4's 60-second target.

One worker serves every plan: `startWorker({ plans })`, with one front, one sealed fake host and one sealed child per call, used once. At start the worker copies the project's loadable files, every entry but the dot entries and `node_modules`, plus `.baori/tools.json`, into a snapshot beside its scratch folder, and forks the fake host and every call's child from that snapshot, so a later build does not change the code a running worker runs. The snapshot links the project's installed packages and its committed answers in `.baori/pinned`, so a call recorded while the worker runs still answers on the next play. A relative import that leaves the snapshot resolves as it would from the project. A child reads the snapshot and writes only its scratch folder. A request naming an agent it does not hold is refused before any answer runs.

The sealing does not stop signals. A sealed child runs as the same OS user as the front, and Node's permission model does not gate `process.kill`, so a tool can signal the front and any process of that user. No mechanism closes this on both macOS and Linux without privilege, so it stays a named limit (TD-01M6P9JT3SZVSCS6E8EPN00PDK): run the guard and worker as a dedicated user, in a container, or on Linux in their own PID namespace, and keep the sandbox step before live mode.

Both processes serve on loopback, in fakes mode, and dev never passes `--allow-remote`.

### Stopping

SIGINT, SIGTERM and SIGHUP take one path: the worker stops, then the guard, then the scratch folder goes, and dev exits 0. A second signal during the stop changes nothing.

The guard has its own process group, so a terminal's Ctrl+C reaches it only through dev, after the worker has stopped. An exit hook kills it for as long as it runs. The sealed child is in dev's group and does get that Ctrl+C. Dev tells that from a crash by whether it heard a signal itself, and since the child's exit can arrive first, a child killed by a signal waits up to 500 ms for dev's own. Either process exiting first stops the other, and dev exits 1 naming which died.

Two limits are named:

- SIGKILL of the CLI runs no hook. The sealed child stops with its channel, and the guard is left running.
- A signal has to reach dev. npm does not pass SIGHUP on, so a SIGHUP sent to the `npm run dev` process alone leaves dev, the guard and the sealed child running. A closing terminal signals the whole group, which is fine; measured by hand on macOS.

Mac and Linux only: the stop, SIGHUP, detached-group and negative-pid behaviour is not promised on Windows.

### What a developer should know

- A `baori build` from another terminal lands with no restart. Every half second dev reads the names, times and sizes of the direct `.json` files of `.baori/plans`, so a replaced file counts even with equal bytes, and it takes the set once two reads agree, within two seconds. The baseline is read right after dev's first build, so a build landing during the guard build still counts. It checks the plans, starts a new worker on them on a free port and calls `POST /api/reload` with `{worker, digests}`. A 409 is tried again on the next read, up to five tries for one landing, and the last prints the guard's sentence once. Samples change only after an accepted swap, and a sample no longer in the project goes. Workers are matched by the generation the guard answers with, never by address, as a port can come back to a later worker. The guard process never restarts, so its store and every waiting approval survive.
- A run keeps the worker it started on, and that worker keeps the code of its snapshot, so a held run's later steps run the old code after a rebuild. An old worker stops once none of its runs is alive, read from `GET /api/workers`. A parked run nobody settles holds its worker until dev stops, and each rebuild during a hold keeps one more process.
- A rebuild that fails changes nothing: the old worker and plans stay, new runs still work, the view does not redraw, and dev prints one sentence, `rebuild-kept`. A 409 from the guard means a newer build landed, and the next tick tries again. There is no watch on source.
- Source edited after a build and before the new worker loads gives a worker newer than the plan. Run `baori build` again.
- Runs live in the store at `storage/baori.db`, so a paused approval survives Ctrl+C and a run that was running is resumed from its record after a restart. The test harness gives each dev run its own copy of the project, so each one opens its own store. `baori doctor` shows a store row read from `guard store`.
- A second run of the printed command adds a second pending approval, told apart by its id. Answering one twice stays refused with its conflict sentence. In the demo, a second run of the printed command answered in one dev then fails at the refund with "already done once for order A-1001", followed by the rule and the restart: the `unique: [orderId]` rule of `agent.yaml`, which the guard claims in the store and never releases, so it holds across a restart of dev and only removing `storage/baori.db` clears it. Play on the view steps through the samples and reaches that after four runs.
- The API has no authentication, so any program on this machine can answer an approval over the printed address. That is why it stays on loopback.

## The store choice

`config/store.ts` calls `defineStore({ connection })` with the name of one connection of `config/connections.ts` whose driver is `postgres`, the built-in connection driver whose `url` is secret and read through `env()` only. `baori build` compiles it to `.baori/store.json` (`{ "store": 1, "connection": "<name>" }`, the contract's `store.json`) and removes that file when `config/store.ts` is gone. A missing connection, a driver other than postgres, or any other field is the build error `store-bad-entry`; `defineStore` elsewhere is `store-outside-file`. `config/store.ts` is distinct from `config/storage.ts`, which is reserved for file storage. With no `config/store.ts` the guard keeps its store in `storage/baori.db`, and `baori build` adds `storage/` to `.gitignore`. `baori dev` passes `--store` and `--store-config` to the guard, and `baori doctor` shows the store line from `guard store`.

## Knowledge sync

`src/cli/knowledge/` holds `baori knowledge:sync <set>`: it asks the guard for the report, prints it, takes the go-ahead and asks the guard to apply; reading sources and embedding never run in the CLI. `entry.schedule(Set)` compiles the same sync into a `sync` route. See [reading documents in](../../../knowledge/features/sync/technical.md).
