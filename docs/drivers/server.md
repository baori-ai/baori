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

| Method                             | On a server                                                                                   |
| ---------------------------------- | --------------------------------------------------------------------------------------------- |
| `verifyAccess`                     | Checks the container engine is reachable; names what is missing, never a credential value     |
| `createLocation`                   | Names the server; creates nothing outside it                                                  |
| `attachEnvironment`                | Names the environment's container, run database and data volume                               |
| `deploy`                           | Refuses an unsigned, wrong-key or tag-only image first; migrates, starts, then moves the door |
| `applyScaling`                     | Keeps lanes, reserved lanes, memory and the idle time before sleep                            |
| `wake` / `sleep`                   | Starts or stops the runtime container; the run database stays                                 |
| `schedule` / `unschedule`          | In-process timers through `wakes.Inside`                                                      |
| `pause` / `stop` / `emergencyStop` | The B7 table through `runtime/internal/controls`                                              |
| `health` / `metrics`               | Reads what the driver last saw, without waking anything                                       |
| `estimateCost`                     | Always labelled an estimate                                                                   |
| `inventory`                        | Everything this driver made, by tags                                                          |
| `remove`                           | Stops containers; **never deletes data**: volumes and the run database are kept and listed    |

## Deploy, pinned versions and rollback

A deploy checks the image first with `runtime/internal/imagesig`: an image named by tag only, an unsigned image, one
signed with another key, or a signed payload naming another digest is refused before anything changes. There is no
default trusted key in any environment; with none configured every deploy is refused.

Then the run database is migrated forward, only by additive steps (a step that drops or renames is refused), before the
new release starts and before the front door moves to it. An older release still reads the run database after the
migration. Older releases a run still pins are kept running; the rest are stopped. `Rollback` moves the front door back
to the newest kept release and deletes nothing.

`baori deploy --target server` is the exit path: it deploys a signed image with the customer's own credentials, without
Egret, through `runtime/cmd/deploy`.
