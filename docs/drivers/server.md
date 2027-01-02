# The server driver

The server driver is the first implementation of the B28 driver contract (`runtime/internal/drivers`). It runs a Baori
runtime on the customer's own server ("Use my own server"): the runtime image in a container next to the outbound-only
connector, the run database on the same server, and today's in-process timers. It lives in
`runtime/internal/drivers/server` and passes the shared driver suite in `runtime/internal/drivers/drivertest`, the same
suite the AWS driver runs.

B28 asks every driver to answer the capability questions in its own documentation before it is built. These are the
server driver's answers.

## One business for each installation

One installation serves one business. Its runs, approvals, memory and knowledge all belong to that business. Two
businesses need two installations, each with its own server settings, run database and keys.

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

## After an upgrade

An environment deployed before environments had an owner is refused as `deploy-environment-unclaimed` on its next deploy,
and nothing is changed. If it is yours, run the same `baori deploy` command once with `--claim-environment`, and without
`--application`. Its id, runs and secrets stay. See [whose environment it is](aws.md#whose-environment-it-is).

A location gate runs in the connector of a server. When it attached environments before this version, a present person has
two more things to do, once: see [after an upgrade on the AWS page](aws.md#after-an-upgrade).

## Live mode

A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment: no model and no vendor is
called, and nothing real is sent or changed. The guard's start line says which mode it serves in (`mode=fakes` or
`mode=live`).

**On this target there is no way to set it yet.** The driver starts the container itself, with only the settings an
attach gave it, and `baori deploy --target server` gives one, `BAORI_TRUST_POLICY_DIGEST`. It has no flag, no file and
no install setting for the mode, and a container you change by hand is replaced at the next release. So an environment
this driver runs serves on fakes. A container you start yourself reads the setting like any other. It is an open gap:
[TD-01MB4WM9XP5SXQ4QQTD5MZA2QZ](../instructions/tech-debt/TD-01MB4WM9XP5SXQ4QQTD5MZA2QZ.md).

## Try the passkey page on your own machine

On a real server the "Add a passkey" page is behind the server's own https front. On your own machine you can open it with
no https front, because a browser treats `http://localhost` as safe. Plain http is taken for `localhost` and for
nothing else: **a real server needs https**, and the connector refuses to start with any other plain http address.

**The owner tried these steps on 2 January 2027**, with a connector built from source on a Mac. The owner added a passkey
and then confirmed a made-up release with it on the Go live page. Two tries before that were refused, once for the code
and once as the try server had no trust policy. They led to the check of the code before the browser makes a passkey.

Not shown by that try: which browser it was and where it kept the passkey, a cancel (step 6), a second device, and a real
server behind https. What changed after it is proven with Chromium's virtual authenticator, and no person has tried the
page since. Use a try server with nothing real on it, as step 7 lets a release go live.

1. Start the connector on your machine with the settings it needs ([Server settings](#server-settings)) and these two:

   ```sh
   BAORI_CONNECTOR_PUBLIC_ADDR=127.0.0.1:8444
   BAORI_CONNECTOR_ORIGIN=http://localhost:8444
   ```

   Write the origin with no path and no slash at the end. In a container, bind `0.0.0.0:8444` and publish it as
   `127.0.0.1:8444:8444`, so no other machine reaches it. The server must hold a trust policy, as the page takes only a
   person that policy names.

2. Find your person id: it is `keys[].person` in the trust policy.
3. Ask for a code, on the machine and with the settings the connector runs with:

   ```sh
   connector passkey:code --person <person id>
   ```

   The code works once, for 10 minutes. For a new one, run the command again. In a container the program is
   `/connector`.

4. Open `http://localhost:8444/_baori/v1/passkeys/new`. Use `localhost` and not `127.0.0.1`, as a passkey
   belongs to the name in the address.
5. Fill in the code and press **Add passkey**. The server checks the code first, and only then the browser asks for your
   finger or your device's password. The page says **Passkey added**.
6. If you cancel, the page says "No passkey was added. It was cancelled, or this browser or device cannot keep one.
   Nothing changed. Try again, or use another browser or device." Press **Add passkey** again: the code is not used up.
7. Use the passkey on a production release that waits for a person: open
   `http://localhost:8444/_baori/v1/go-live/<release digest>`, press **Go live** and confirm.

Each person has one passkey on a server. A second one is refused with `passkey-registered`. If the page or the browser
refuses, write down what it said on [issue 193](https://github.com/baori-ai/baori/issues/193).

These words are those of a connector built from this source since 2 January 2027. The connector image that Baori pins was
built before, and gets them with the next release.

### When the page refuses

The server checks the code, then that the trust policy names you, then that you have no passkey here yet. A refusal at
this point comes before the browser makes a passkey, so none is left on your device.

| The page says                                                                                                    | What to do                                                        |
| ---------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| "Ask for a new enrol code on the server; this one is used or older than 10 minutes."                             | Correct the code, or ask for a new one                            |
| "This server's trust policy does not name you. Ask the server owner to add you, then try again with a new code." | The server owner adds you to the trust policy                     |
| "You already have a passkey on this server. Use it to confirm, or ask the server owner to remove it."            | Use it, or have it [removed](#remove-the-passkey-of-a-person)     |
| "Wait a minute, then send it again."                                                                             | Wait a minute; the same code works while it is valid              |
| "The server did not answer. Nothing changed. Try again."                                                         | Check that the connector runs and that its https front reaches it |
| "This browser could not use a passkey here. Nothing changed. Try another browser or device."                     | Use another browser or device                                     |

On the Go live page and the other confirm pages a cancel says "Passkey cancelled. Nothing changed. Try again when you are
ready. No passkey for this server on this device? Ask the server owner for an enrol code to add one."

**A passkey can still be left behind** when the last step is refused after the browser made it: the code or the 2 minutes
of the page ran out, or another request from your address used the last of the 6 tries of a minute. Delete the newest
passkey for this server on your device, wait a minute, and use the same code while it is valid. After that, ask for a new
one. That a try is not kept free for the last step is an open debt:
[TD-01MBAT8E7W08RH9R7X92H0GTZ8](../instructions/tech-debt/TD-01MBAT8E7W08RH9R7X92H0GTZ8.md).

### Remove the passkey of a person

Do this when a person lost the device, or when Go live does not find a passkey that was added. A passkey added with an
older connector, v0.1.1 or a build from before 2 January 2027, may be one that Go live cannot find.

Delete one file in the connector folder, `BAORI_CONNECTOR_DIR`: `passkeys/<PERSON ID>.json`, with the person id in
capitals. Leave the other files there as they are. On the host:

```sh
rm "<connector folder>/passkeys/<PERSON ID>.json"
```

In a container, use a helper container that mounts the same volume, as the connector image has no shell:

```sh
docker run --rm -v <connector volume>:/connector alpine rm "/connector/passkeys/<PERSON ID>.json"
```

The connector needs no restart. The old passkey confirms nothing from then on. Ask for a new code as in step 3 above, and
the person adds a new passkey with it. The person also deletes the old passkey on the device, as the server cannot do that.

No command does this yet and the removal writes no audit line, so note who did it and when:
[TD-01MBAT8DAWKXGTVSDS2HDAKXHE](../instructions/tech-debt/TD-01MBAT8DAWKXGTVSDS2HDAKXHE.md).

## Deploy, pinned versions and rollback

Only the plan is pinned. A waiting run keeps the plan it started with, but its next step runs on the code of the release that is live then. Continuing on the version a run started on works on AWS alone ([TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y](../instructions/tech-debt/TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y.md)).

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

## The Egret framework pieces (change 01M985KK65DZ04KQKHY6E2M1X5, 7 December 2026)

These are the pieces Egret's build waited on. Egret must re-pin `contract-v1.0.0-rc.4`, cut from main after this change, before it talks to a server built from it.

- **The config version road.** `PUT /_baori/v1/environments/{environment}/config` takes a signed config upload. Before the lock it checks the media type, the payload type, the signature, `checkConfigVersion` on the verified bytes, the environment, the key scope and the fit. Under one lock per agent and environment it then checks the chain and the owner rule and stores the version. A sequence at or below the last applied one is refused (`config-sequence-stale`); a resend of the applied version answers `already-applied`. When nothing is applied yet, the first version the server sees starts the chain, whatever its sequence. A sequence may skip numbers.
- **The owner rule.** A widening or unknown-class version applies only when the signing key is a strict presence key and its person is the owner. The owner is the person `approvers.json` names under the fixed issuer `baori-key`, as in `"users": {"baori-key": "<person id>"}` with `operator: true`. The `<person id>` is the `keys[].person` id of the trust policy. The role is never read from a token, the document or Egret.
- **Applying a version.** The connector writes `config-applied.json` in the applied settings folder, `BAORI_APPLIED_DIR`, on a volume of its own. With that setting unset, it writes the file in its own folder, where no guard reads it, and warns once as it starts. The guard mounts the applied volume read-only and never mounts the connector's own folder, which holds the server key, the trust policy chain, passkeys and replay marks. A version applies to new runs only; a running run keeps the version it started with. Pause on refuses new runs with 422.
- **`runs.max_per_day`.** The guard counts runs per agent and day in `runs-per-day.json`, under the lock file `runs-per-day.json.lock` beside it, in its own state folder, `BAORI_GUARD_STATE_DIR`. The count is never kept in the connector's folder. A run past the limit is refused `runs-per-day-reached` with 422. The count is spent only after the control's start check. When the run record fails, that one count is given back to the UTC day it was spent on, never to the next day and never below zero. A guard with no `BAORI_APPLIED_DIR` warns once: applied settings and the daily limit are then off. A guard with no `BAORI_GUARD_STATE_DIR` warns once and keeps the count in memory, so a restart starts the day again. A guard that waits more than 10 seconds for the lock, or cannot write the count, refuses the run.
- **The server identity.** Enrol and observed state carry `server_origin` and `server_name`. A name is never sent without its origin, and an identity that does not have the contract shape is refused `enrol-refused`; a request with neither still enrols. Observed state also carries `counts.environments` and a strict people count, and a failed progress step carries its code.
- **Statement audience.** Every statement must name this server. A server with no `BAORI_CONNECTOR_ORIGIN` takes a statement addressed to its enrolled id, the server fingerprint. A server with an origin takes a statement addressed to its name or to its id. Once a trust policy names a project, the statement must name that project too.
- **The location gate.** `PUT /_baori/v1/locations/{location}` and `PUT /_baori/v1/locations/{location}/environments/{environment}` take a signed location request and call the driver's `CreateLocation` and `AttachEnvironment` (see [the AWS driver](aws.md#the-location-gate-on-aws)).
- **Comparison and samples.** `GET` and `POST /_baori/v1/compare` and `/_baori/v1/samples` serve two new viewing-link purposes, `compare` and `samples`. The purposes are now `names`, `compare` and `samples`; `changes` stays retired. The compare page shows the exact flow and `agent.yaml` setting differences between two environments, not code lines, each setting under its plain label then its exact name.
- **The licence clock.** The sync reply carries `licences[]`. The connector keeps each licence signed by Eliyce in the licence folder, with a `.clock` file, and refuses any other. The clock keeps an anchor in `.clock`: its first time, then each time it reads within 31 days of the anchor, and the issue time of each newer signed licence. A wrong future time, read any number of times, moves `.clock` at most 31 days past the anchor, and the anchor then moves on only as time really passes while the guard runs. Once the system time is right again, the clock comes back to it by itself, with no new licence. A newer signed licence from Egret also mends a wrong future time. A clock set back never reads earlier than the anchor and keeps moving on at real speed, timed on the process's monotonic clock, so a licence still ends on time and is never revived. A newer licence issued ahead of the clock never moves the anchor past the clock. A store agent runs only on a valid licence, and a running store agent stops at its next checkpoint when the licence ends. Licence refusals answer 422. The customer's own agents never read a licence.
- **CI signing.** A CI job may sign a release with a stored key on any provider. CircleCI and Buildkite may also sign keyless, pinned on their exact issuer and subject. Their Fulcio certificates carry no branch, so the pipeline definition (Buildkite) or project slug (CircleCI) is the bound the cryptography checks; the branch is not. A branch pinned for CircleCI or Buildkite is a label, not a bound. The release ci line names a stored-key release `stored-key`, and the listing shows `test_key_help`. `policy-ci-name-only` asks a pin to name 1.15 and 1.17, except an exact CircleCI or Buildkite pin.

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
- `--estimate` prints the cost and changes nothing: it checks the access, and creates, attaches and installs nothing. On
  every target `--lanes`, `--reserved` and `--memory-mb` say the size to price; unnamed, it is 1 lane, 0 reserved and
  1024 MB. On AWS lanes only cap how many calls run at once, and on
  Azure and Google Cloud how many copies, so they add no cost there, and the basis says so.
- `--presence-key` is the presence public key file (PEM or DER), which `baori key:presence` writes. It is needed only
  when no trust policy is held in `.baori/trust` yet. Deploy asks the presence helper where that key sits and records it
  in the policy as `secure-enclave` or `hardware-key`; a key in software is refused.
- `--first-policy-digest sha256:<64 hex>` is passed by the CLI to `runtime/cmd/deploy` on every run. Deploy sets it as
  `BAORI_TRUST_POLICY_DIGEST` on the server, and the server keeps the first value.
- `--key`, `--image`, `--payload` and `--signature` are unknown options (`deploy-bad-flag`).

The CLI builds the first policy with `@baori/signer` and a random person id, signs it once with the presence key, and
uploads it on `PUT /_baori/v1/policies/{digest}`. The server takes it only when its digest equals
`BAORI_TRUST_POLICY_DIGEST`, and only once (`first-policy-no-setting`, `first-policy-digest-mismatch`,
`first-policy-already-enrolled`). A rerun reuses the held policy, so it asks for no new touch. Once `BAORI_TRUST_POLICY_DIGEST` is set, every desired state is refused with `policy-unknown` until the named first policy is held (fail closed); an install that names no policy keeps working on the single image key.

Deploy installs only the runtime that this Baori version pins. The pin (`runtime/cmd/deploy/runtime-pin.json`) is checked
with Baori's release public key embedded in deploy (`runtime/cmd/deploy/release-key.pub`); a pin signed with another key
is refused with `deploy-pin-mismatch` or `deploy-wrong-key`. The release pipeline fills both files, so a
published Baori installs with no setting. A build whose files are empty refuses every run, an estimate too, with
`deploy-key-unset`. Tests point `BAORI_DEPLOY_PIN_FILE` and `BAORI_DEPLOY_PIN_KEY_FILE` at a test pin and key. Either one makes deploy print one
stderr line saying a test override is in effect, and its JSON line carries `"override": true`.

Since the swappable cryptography change `release-key.pub` and the runtime pin are lists of key records, one per lock, and a pinned release must carry both of Baori's locks (ECDSA P-256 and ML-DSA-65, in `release.locks.json`) from the current key generation; a release signed only by Sigstore or cosign is refused.

On a server, deploy also installs the connector as environment `<env>-connector`. It serves the policy upload route.

### Server settings

The install command carries every setting the connector reads, and this table is the one list of them. The Go deploy
(`runtime/cmd/deploy/act.go`, `settingsOf`) sets only `BAORI_TRUST_POLICY_DIGEST`; the install command carries the rest.
A setting with a file form also reads `<NAME>_FILE`, a file holding the value; the two forms are the same setting.
The connector checks every file form setting (`secretfile.Names` in `runtime/internal/egret/secretfile`) before it
wires anything: a `_FILE` path that is missing, a folder, unreadable or empty stops the start, and a setting set both directly and as `_FILE` stops the start too. One message names every such setting and its path, never a value.
A test (`test/connector-settings-contract.test.ts`) keeps this table equal to the settings the connector's code reads.

The TLS front (nginx or the cloud front door) can carry a certificate from any certificate authority, Google Trust Services included, by configuration. Baori builds no certificate ordering code; issuing the certificate is Egret's step 14.5, not Baori's. Another Baori agent's guard calls this server with TLS 1.3 and the post-quantum key exchange X25519MLKEM768 only, so the front must offer it: for nginx, a build on OpenSSL 3.5 or later (nginx 1.29 Alpine images are), with `ssl_protocols TLSv1.3;` and `ssl_ecdh_curve X25519MLKEM768;`.

| Setting                             | Install command             | File form (`_FILE`) | What it does                                                                                                                                                                                                                                                                                                                                                                                               |
| ----------------------------------- | --------------------------- | ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `BAORI_CONNECTOR_ORIGIN`            | Required                    | no                  | This server's own https origin, the relying party of its passkeys; `http://localhost:<port>` is taken for a try on your own machine. Unset, no passkey page is served and a production release or a widening policy waits                                                                                                                                                                                  |
| `BAORI_CONNECTOR_PUBLIC_ADDR`       | Required                    | no                  | The address the connector's public listener binds, behind TLS. It serves the passkey, names and policy pages, and the set-up page when the proof key digest is set                                                                                                                                                                                                                                         |
| `BAORI_ENROL_PROOF_KEY_SHA256`      | Optional                    | no                  | The sha256 (64 lowercase hex) of the enrolment proof key. The AWS quick-create link carries this digest, never the key. Set, and with no proof key setting, the connector waits on the set-up page for the matching key before it enrols                                                                                                                                                                   |
| `BAORI_ENROL_PROOF_KEY`             | Optional                    | yes                 | The enrolment proof key itself. It wins over the set-up page, which is then not served                                                                                                                                                                                                                                                                                                                     |
| `BAORI_ENROL_CODE`                  | Required on the first start | yes                 | The one-time enrolment code Egret issued                                                                                                                                                                                                                                                                                                                                                                   |
| `BAORI_EGRET_ADDR`                  | Required                    | no                  | The https address of Egret the connector enrols with                                                                                                                                                                                                                                                                                                                                                       |
| `BAORI_EGRET_CA`                    | Optional                    | yes                 | A CA certificate for Egret's address, for a private Egret                                                                                                                                                                                                                                                                                                                                                  |
| `BAORI_EGRET_DOCUMENT_KEY`          | Required                    | yes                 | The public key that checks Egret's signed documents (base64)                                                                                                                                                                                                                                                                                                                                               |
| `BAORI_EGRET_DOCUMENT_KID`          | Optional                    | no                  | The key id of the document key                                                                                                                                                                                                                                                                                                                                                                             |
| `BAORI_EGRET_DOCUMENT_SCHEME`       | Optional                    | no                  | The signature scheme of Egret's documents. Default `ecdsa-p256-sha256`                                                                                                                                                                                                                                                                                                                                     |
| `BAORI_EGRET_KEY_RECORDS`           | Optional                    | yes                 | The key list Egret publishes, copied from Egret as it is. Set, every Egret document must carry both of its signatures from one key set, and the document key settings are not used                                                                                                                                                                                                                         |
| `BAORI_EGRET_GATE_KEYS`             | Optional                    | yes                 | The keys Egret signs gate operations with, a JSON list of one or two `{kid, alg, pub}` you copy from Egret. Two only while you replace one. Unset, the gate refuses every operation Egret asks. A key that is also a document key of Egret or a key of the trust policy stops the start                                                                                                                    |
| `BAORI_EGRET_ROOT_KEY`              | Optional                    | yes                 | The public key of Egret's root, when the connector is to check against one                                                                                                                                                                                                                                                                                                                                 |
| `BAORI_EGRET_ROOT_KID`              | Optional                    | no                  | The key id of the root key                                                                                                                                                                                                                                                                                                                                                                                 |
| `BAORI_EXPECT_SERVER_FINGERPRINT`   | Optional                    | yes                 | The fingerprint the Egret server's certificate must have                                                                                                                                                                                                                                                                                                                                                   |
| `BAORI_EXPECT_DOCUMENT_FINGERPRINT` | Required with a proof key   | yes                 | The fingerprint Egret's document key must have. With a proof key (`BAORI_ENROL_PROOF_KEY` or the set-up page) the connector checks it by machine, so an install that carries a proof key or its digest must carry this too                                                                                                                                                                                 |
| `BAORI_ENVIRONMENT`                 | Required                    | no                  | The name of the environment this connector serves                                                                                                                                                                                                                                                                                                                                                          |
| `BAORI_RELEASE`                     | Optional                    | no                  | The release the connector reports to Egret                                                                                                                                                                                                                                                                                                                                                                 |
| `BAORI_CONNECTOR_STATE`             | Required                    | no                  | The connector's state file. Its folder is the connector folder when `BAORI_CONNECTOR_DIR` is unset. With neither set, the connector and its local commands refuse to start                                                                                                                                                                                                                                 |
| `BAORI_CONNECTOR_DIR`               | Optional                    | no                  | The connector's folder for its stores, histories and held files. Only the connector mounts it; the guard never does                                                                                                                                                                                                                                                                                        |
| `BAORI_APPLIED_DIR`                 | Optional                    | no                  | The folder the connector writes `config-applied.json` in, on a volume of its own that the guard mounts read-only and reads with the same setting. Unset, the connector writes it in its own folder and no guard reads it                                                                                                                                                                                   |
| `BAORI_GUARD_STATE_DIR`             | Optional                    | no                  | The guard's own state folder, where it keeps `runs-per-day.json` and its lock file. Only the guard reads it. Unset, the guard keeps the day's count in memory                                                                                                                                                                                                                                              |
| `BAORI_CONNECTOR_HEALTH_ADDR`       | Optional                    | no                  | The address of the health listener, which never serves the set-up page                                                                                                                                                                                                                                                                                                                                     |
| `BAORI_TRUST_POLICY_DIGEST`         | Optional                    | no                  | The digest of the first trust policy the server may enrol. Unset refuses every first policy                                                                                                                                                                                                                                                                                                                |
| `BAORI_TRUST_POLICY_FILE`           | Optional                    | no                  | The first trust policy file the install command hands over                                                                                                                                                                                                                                                                                                                                                 |
| `BAORI_TRUST_POLICY_BUNDLE_FILE`    | Optional                    | no                  | The signed bundle that goes with the first trust policy file                                                                                                                                                                                                                                                                                                                                               |
| `BAORI_EGRET_ORIGIN`                | Optional                    | no                  | The one https origin that may frame the names page. Empty or invalid refuses every frame                                                                                                                                                                                                                                                                                                                   |
| `BAORI_BRAND`                       | Optional                    | no                  | The footer brand: empty or `baori` shows "Baori by Eliyce", `egret` shows "Egret with Baori by Eliyce"                                                                                                                                                                                                                                                                                                     |
| `BAORI_SERVER_NAME`                 | Optional                    | no                  | This server's name as a viewing link names it. Unset, or not a valid name, the host of the origin. Ignored with no origin                                                                                                                                                                                                                                                                                  |
| `BAORI_APPROVERS_FILE`              | Optional                    | no                  | The guard's `approvers.json`, read for the owner rule of the config version road. Unset, no one is the owner, so only a narrowing config version applies                                                                                                                                                                                                                                                   |
| `BAORI_LOCATION_DRIVER`             | Optional                    | no                  | The driver the location gate creates locations and attaches environments with. Only `aws` is known. Unset, the location routes refuse every request                                                                                                                                                                                                                                                        |
| `BAORI_LOCATION_COMPANY`            | Optional                    | no                  | The company name the location gate names new resources with                                                                                                                                                                                                                                                                                                                                                |
| `BAORI_LOCATION_ROLE_ARN`           | Optional                    | yes                 | The customer's own AWS role the location gate assumes for every call. Set together with `BAORI_LOCATION_EXTERNAL_ID`; one without the other stops the start                                                                                                                                                                                                                                                |
| `BAORI_LOCATION_EXTERNAL_ID`        | Optional                    | yes                 | The external id the customer's role trust policy asks for. Set together with `BAORI_LOCATION_ROLE_ARN`                                                                                                                                                                                                                                                                                                     |
| `BAORI_EGRET_SETTINGS_DATABASE_URL` | Optional                    | yes                 | The database address of the egret_settings user the connector applies the egret_settings migrations with. Unset, no migration runs and the report leaves out the settings schema version. Unreachable (10 s connect timeout), the connector logs it by setting name, never the value, starts anyway without the schema version, and tries again on the next start. A checksum mismatch still refuses start |
| `BAORI_RUN_LOG_DIR`                 | Optional                    | no                  | The folder of the run log, shared by the guard and the connector. Unset turns the run log off and its route off                                                                                                                                                                                                                                                                                            |
| `BAORI_POLICY_FEED`                 | Optional                    | no                  | The policy feed file the connector writes and the guard reads, on a shared volume                                                                                                                                                                                                                                                                                                                          |
| `BAORI_GUARD_COUNTS`                | Optional                    | no                  | The counts file the guard writes and the connector reads                                                                                                                                                                                                                                                                                                                                                   |
| `BAORI_GUARD_URL`                   | Optional                    | no                  | The guard's address for observed state and erase                                                                                                                                                                                                                                                                                                                                                           |
| `BAORI_GUARD_API_KEY`               | Optional                    | yes                 | The guard API key the connector reads observed state with                                                                                                                                                                                                                                                                                                                                                  |
| `BAORI_ERASE_SALT`                  | Optional                    | yes                 | The secret erase receipts fingerprint a person with. Unset refuses every erase                                                                                                                                                                                                                                                                                                                             |
| `BAORI_RELEASE_HOLD_DAYS`           | Optional                    | no                  | How many days a kept signed release may hold erased data. Default 90                                                                                                                                                                                                                                                                                                                                       |
| `BAORI_BACKUP_HOLD_DAYS`            | Optional                    | no                  | How many days the operator's backups keep data. Unset, the receipt lists no backup                                                                                                                                                                                                                                                                                                                         |
| `BAORI_IMAGE_KEY`                   | Optional                    | yes                 | The key that checks signed images. A key that cannot be read stops the start. A location gate with none refuses every deploy as `gate-image-key-missing`                                                                                                                                                                                                                                                   |
| `BAORI_IMAGE_REPOSITORY`            | Optional                    | no                  | The repository the connector pulls images from                                                                                                                                                                                                                                                                                                                                                             |
| `BAORI_REGISTRIES`                  | Optional                    | no                  | The registries the connector may pull from, comma separated                                                                                                                                                                                                                                                                                                                                                |
| `BAORI_DOCKER_SOCKET`               | Optional                    | no                  | The container engine's socket                                                                                                                                                                                                                                                                                                                                                                              |
| `BAORI_BUILDER_RUNTIME`             | Optional                    | no                  | The container runtime the server builder uses                                                                                                                                                                                                                                                                                                                                                              |
| `BAORI_BUILDER_TIMEOUT`             | Optional                    | no                  | How long one build may take                                                                                                                                                                                                                                                                                                                                                                                |
| `BAORI_BUILDER_CPUS`                | Optional                    | no                  | The processors one build may use                                                                                                                                                                                                                                                                                                                                                                           |
| `BAORI_BUILDER_MEMORY`              | Optional                    | no                  | The memory one build may use                                                                                                                                                                                                                                                                                                                                                                               |
| `BAORI_BUILDER_PIDS`                | Optional                    | no                  | The processes one build may start                                                                                                                                                                                                                                                                                                                                                                          |
| `BAORI_BUILDER_SLOTS`               | Optional                    | no                  | How many builds run at once                                                                                                                                                                                                                                                                                                                                                                                |
| `BAORI_BUILDER_QUEUE`               | Optional                    | no                  | How many builds may wait                                                                                                                                                                                                                                                                                                                                                                                   |
| `BAORI_BUILDER_SCRATCH`             | Optional                    | no                  | The scratch space one build may use                                                                                                                                                                                                                                                                                                                                                                        |
| `BAORI_BUILDER_MIN_FREE`            | Optional                    | no                  | The free disk a build needs before it starts                                                                                                                                                                                                                                                                                                                                                               |
| `BAORI_BUILDER_REGISTRY`            | Optional                    | no                  | The package registry host and port a build may reach                                                                                                                                                                                                                                                                                                                                                       |
| `BAORI_BUILDER_IMAGE`               | Optional                    | no                  | The image builds run in                                                                                                                                                                                                                                                                                                                                                                                    |
| `BAORI_BUILDER_PROXY_IMAGE`         | Optional                    | no                  | The image of the build's egress proxy                                                                                                                                                                                                                                                                                                                                                                      |
| `BAORI_BUILDER_BUILD`               | Optional                    | no                  | The build the egress proxy serves                                                                                                                                                                                                                                                                                                                                                                          |

The AWS quick-create link carries `BAORI_ENROL_PROOF_KEY_SHA256`, the digest, in place of the secret: the link never holds
the proof key. With the digest set, the connector serves the set-up page at
the server's public https address, `https://<BAORI_CONNECTOR_ORIGIN host>/_baori/v1/setup` (the `SetupPageUrl` stack
output egret-cli adds), not `BAORI_CONNECTOR_PUBLIC_ADDR`, which is a bind address. The hourly waiting line names that
link when `BAORI_CONNECTOR_ORIGIN` is set. It takes only a key
whose sha256 matches, and enrols once it holds one. The proof key has one source, in this order:

1. `BAORI_ENROL_PROOF_KEY` (env or `_FILE`) wins, and no set-up page is served.
2. Both it and `BAORI_ENROL_PROOF_KEY_SHA256` set with a sha256 that differs stops the start with one named sentence; set and matching uses the setting and the set-up page answers `setup-closed`.
3. `BAORI_ENROL_PROOF_KEY_SHA256` without `BAORI_CONNECTOR_PUBLIC_ADDR` stops the start with a named error.
4. Neither set keeps today's behaviour.

The run log keeps runs for 7 days. Each answer is cut at 2 KiB, a run keeps at most 200 steps and 1 MiB, and an
environment keeps at most 50 MiB (the oldest runs go first). The guard needs `BAORI_ENVIRONMENT` when the run log is on.
