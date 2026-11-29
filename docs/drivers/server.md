# The server driver

The server driver is the first implementation of the B28 driver contract (`runtime/internal/drivers`). It runs a Baori
runtime on the customer's own server ("Use my own server"): the runtime image in a container next to the outbound-only
connector, the run database on the same server, and today's in-process timers. It lives in
`runtime/internal/drivers/server` and passes the shared driver suite in `runtime/internal/drivers/drivertest`, the same
suite the AWS driver runs.

B28 asks every driver to answer the capability questions in its own documentation before it is built. These are the
server driver's answers.

## Capability questions

### Database reach without standing network cost

The run database is on the same server as the runtime: the embedded file store (`--store embedded`) or a Postgres the
customer runs beside it, reached over the local network or a unix socket. There is no NAT gateway, no VPC endpoint and no
other network resource that costs money while idle. The only cost is the server the customer already pays for.

### Database pause and wake time

The database does not pause. The embedded store is a file the guard opens at start, and a local Postgres stays up with
the server. Wake time is zero, so `Wake` and `Sleep` only start and stop the runtime container; they never touch the run
database, and `Sleep` keeps every byte of it.

### Front desk store

The front desk is the in-process desk (`runtime/internal/store/frontdesk`, `Inside`), bounded at 100,000 items, or the
desk table in the run database when the store is durable. Nothing outside the server is needed.

### Invocation ceiling and streaming

There is no invocation ceiling: the runtime is a long-running process, so a run lasts as long as its own deadlines
allow. Callers who wait follow B25: an answer within about 25 seconds in the same call, then a streaming address over
server-sent events for one long answer, with no platform cap on its length.

### WebSockets

The server driver has no WebSocket endpoint of its own. Live updates use the built-in event stream (server-sent events
with `seq`, resume from the last `seq` and a heartbeat every 5 minutes) or the Pusher-protocol broadcaster when one is
configured (Reverb, Pusher or Soketi).

### One-time and repeating wakes

Wakes stay in process. `Schedule` and `Unschedule` go through `wakes.Inside`, the scheduler of a guard whose own loops
keep the time, so nothing outside the guard is armed: a one-time wake is the guard's own timer at its time, and a
repeating wake is its own loop on the cadence. The driver records every scheduled wake so `Inventory` lists it.

### Queue

No outside queue. Runs queued for later wait in the run database, and the guard's own loops take them in order. A crash
loses nothing that the run database holds.

### Secret store

Secrets are read where the customer keeps them on the server: environment variables or a secrets folder with one file
per secret (`--secrets <dir>` or `BAORI_SECRETS_DIR`), including the memory key. The driver reads only the names of the
places (`Credentials.Source`), never logs a value, never writes one into an image, never returns one in an error and
never sends one to Egret.

### Object store lifecycle

Large values are kept in the run database or the run folder on the server's disk. There is no outside object store, so
there is no lifecycle rule to keep: what the retention settings expire is removed by the guard's own sweep. `Remove`
never deletes any of it.

### Account concurrency limits and reserved capacity

There is no account limit beyond the server itself: lanes are the guard's own worker lanes, bounded by the server's CPU
and memory. Reserved capacity is the lanes kept warm in the running container, so `ApplyScaling` sets lanes, reserved
lanes, memory and the idle time before sleep. `EstimateCost` is always labelled an estimate, and for this driver it is
zero beyond the server the customer already pays for.

## How the methods behave

| Method                             | On a server                                                                                  |
| ---------------------------------- | -------------------------------------------------------------------------------------------- |
| `verifyAccess`                     | Checks the container engine is reachable; names what is missing, never a credential value    |
| `createLocation`                   | Names the server; creates nothing outside it                                                 |
| `attachEnvironment`                | Names the environment's container, run database and data volume                              |
| `deploy`                           | Checks the runtime pin with Baori's release key first; migrates, starts, then moves the door |
| `applyScaling`                     | Keeps lanes, reserved lanes, memory and the idle time before sleep                           |
| `wake` / `sleep`                   | Starts or stops the runtime container; the run database stays                                |
| `schedule` / `unschedule`          | In-process timers through `wakes.Inside`                                                     |
| `pause` / `stop` / `emergencyStop` | The B7 table through `runtime/internal/controls`                                             |
| `health` / `metrics`               | Reads what the driver last saw, without waking anything                                      |
| `estimateCost`                     | Always labelled an estimate                                                                  |
| `inventory`                        | Everything this driver made, by tags                                                         |
| `remove`                           | Stops containers; **never deletes data**: volumes and the run database are kept and listed   |

## Deploy, pinned versions and rollback

A deploy checks the image first with `runtime/internal/imagesig`: an image named by tag only, an unsigned image, one
signed with another key, or a signed payload naming another digest is refused before anything changes. The key is
Baori's release key embedded in deploy; with none in the build every deploy is refused.

Then the run database is migrated forward, only by additive steps (a step that drops or renames is refused), before the
new release starts and before the front door moves to it. An older release still reads the run database after the
migration. Older releases a run still pins are kept running; the rest are stopped. `Rollback` moves the front door back
to the newest kept release and deletes nothing.

`baori deploy --target server` is the exit path: it sets up the server with the customer's own credentials, without
Egret, through `runtime/cmd/deploy`. It never runs a release; a release reaches the server with `baori release` on the
runtime road.

## What the 28 November 2026 change means for a server (change 01M8HT3D7RWRDKE506V8H6E9JV)

- **Branches stay in one process.** The server has no invocation seam, so `split.Branches` keeps every parallel branch in the group's process (ruling OQ-A, "the server keeps one process"). Only the Lambda driver sends branches to their own invocations.
- **waitFor deadlines run in process.** With no wake scheduler, the guard times a parked `waitFor` deadline on its own clock and, when it restarts, arms the parked deadlines once at start. A deadline that passes ends the step by its `otherwise`; a late targeted event is refused 410, or 409 when another event settled the step.
- **Deliveries.** A guard on `--wakes inside` still delivers nothing and says so at start, so inline first send, owner resend and secret rotation apply where wakes are armed. The fence refuses the IPv6 forms that hide a private IPv4 on every target.
- **Rollback.** `Rollback` is unchanged: it moves the front door back to the newest kept release. The release record `.baori/releases/<target>-<environment>.json` is written for the image targets (AWS and the three new clouds); the server driver keeps its own kept releases and writes none. `baori rollback --target server` is refused (the server keeps no agent image), and `baori deploy` has no `--rollback` option.

## Setting up a server with `baori deploy` (change 01M8DZFD8RPKMQGFRDA1JAXWTV, 27 November 2026)

`baori deploy` installs or updates the runtime and enrols the first trust policy. It takes no release input.

```sh
baori deploy --target server --to <runtime address> [--presence-key <file>]
```

- `--to` is the runtime's address. It is required unless `--estimate` is given.
- `--presence-key` is the presence public key file (PEM or DER). It is needed only when no trust policy is held in
  `.baori/trust` yet.
- `--first-policy-digest sha256:<64 hex>` is passed by the CLI to `runtime/cmd/deploy` on every run. Deploy sets it as
  `BAORI_TRUST_POLICY_DIGEST` on the server, and the server keeps the first value.
- `--key`, `--image`, `--payload` and `--signature` are unknown options (`deploy-bad-flag`).

The CLI builds the first policy with `@baori/signer` and a random person id, signs it once with the presence key, and
uploads it on `PUT /_baori/v1/policies/{digest}`. The server takes it only when its digest equals
`BAORI_TRUST_POLICY_DIGEST`, and only once (`first-policy-no-setting`, `first-policy-digest-mismatch`,
`first-policy-already-enrolled`). A rerun reuses the held policy, so it asks for no new touch. Once `BAORI_TRUST_POLICY_DIGEST` is set, every desired state is refused with `policy-unknown` until the named first policy is held (fail closed); an install that names no policy keeps working on the single image key.

Deploy installs only the runtime that this Baori version pins. The pin (`runtime/cmd/deploy/runtime-pin.json`) is checked
with Baori's release public key embedded in deploy (`runtime/cmd/deploy/release-key.pub`); a pin signed with another key
is refused with `deploy-pin-mismatch` or `deploy-wrong-key`. Both files are placeholders today: the release pipeline
fills them before `contract-v1.0.0-rc.2`. Until then every run, an estimate too, refuses with `deploy-key-unset`. Tests
point `BAORI_DEPLOY_PIN_FILE` and `BAORI_DEPLOY_PIN_KEY_FILE` at a test pin and key. Either one makes deploy print one
stderr line saying a test override is in effect, and its JSON line carries `"override": true`.

On a server, deploy also installs the connector as environment `<env>-connector`. It serves the policy upload route.

### Server settings

The connector reads these settings from its environment. Deploy passes each one to the container as an environment
variable.

| Setting                     | What it does                                                                                                    |
| --------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `BAORI_TRUST_POLICY_DIGEST` | The digest of the first trust policy the server may enrol. Unset refuses every first policy                     |
| `BAORI_EGRET_ORIGIN`        | The one https origin that may frame the names page. Empty or invalid refuses every frame                        |
| `BAORI_BRAND`               | The footer brand: empty or `baori` shows "Baori by Eliyce", `egret` shows "Egret with Baori by Eliyce"          |
| `BAORI_RUN_LOG_DIR`         | The folder of the run log, shared by the guard and the connector. Unset turns the run log off and its route off |

The run log keeps runs for 7 days. Each answer is cut at 2 KiB, a run keeps at most 200 steps and 1 MiB, and an
environment keeps at most 50 MiB (the oldest runs go first). The guard needs `BAORI_ENVIRONMENT` when the run log is on.
