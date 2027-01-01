# The AWS driver

The AWS driver is the second implementation of the B28 driver contract (`runtime/internal/drivers`). It runs a Baori
runtime in the customer's own AWS account: the runtime image as a Lambda container image outside any VPC, the run
database on Aurora Serverless v2 reached through the Data API, a DynamoDB front desk, S3 with lifecycle rules, an API
Gateway HTTP front door and WebSocket API, EventBridge Scheduler for the B9a wakes and Secrets Manager holding the memory
key. It lives in `runtime/internal/drivers/aws/driver` and passes the shared driver suite in
`runtime/internal/drivers/drivertest`, the same suite the server driver runs.

Every client (`lambda`, `apigw`, `s3`, `frontdesk`, `secrets`, and the scheduler through
`runtime/internal/wakes/eventbridge`) signs with Signature Version 4 from `runtime/internal/sigv4` through the one
endpoint seam `runtime/internal/drivers/aws` (`BAORI_DRIVERS_AWS_ENDPOINT`, empty in production). There is no AWS SDK
and no emulator-only code path. Cloud words stay inside `runtime/internal/drivers/aws`; nothing in Baori's core assumes
AWS.

A service with one global host, IAM at `https://iam.amazonaws.com`, accepts a request only when it is signed for
us-east-1, whatever region the customer deploys to. So when the endpoint seam is empty, the call client in
`runtime/internal/drivers/aws/call` signs a request to a global host for us-east-1. It decides the host and the signing
region from one check, so the two cannot disagree. A client that reaches the emulator through the seam, and every
regional client, signs for the customer's region. A refused call names the service and the region it was signed for.
Real AWS found this. On 23 November 2026, the first sandbox run in eu-west-3 failed creating the location's IAM role
with `403 SignatureDoesNotMatch`, because IAM requests were signed for eu-west-3. The emulator never checks the signing
region, so `TestAC1AGlobalIAMRequestWithNoSeamIsSignedForUSEast1` and its neighbours in `call_internal_test.go` hold
the credential scope instead. The aws-cn and aws-us-gov partitions sign their own global IAM hosts for other regions
and are not supported yet. A deploy there is refused by AWS ([TD-01M851NF4HMEQX1NSNB1GGY9JN](../instructions/tech-debt/TD-01M851NF4HMEQX1NSNB1GGY9JN.md)).

B28 asks every driver to answer the capability questions in its own documentation before it is built. These are the
AWS driver's answers. Every number about real AWS is an open item below, with the sandbox test that measures it; no
emulator number is reported as a real-AWS result.

## Capability questions

### Database reach without standing network cost

The run database is Aurora Serverless v2 for PostgreSQL, reached through the RDS Data API over HTTPS
(`runtime/internal/store/dataapi`, unchanged). The function runs outside any VPC, so there is no NAT gateway, no VPC
endpoint and no other network resource that costs money while idle. A NAT is used only if the A1 spike fails.

### Database pause and wake time

Aurora Serverless v2 pauses itself at zero capacity after the idle time set on the cluster, and resumes on the first
Data API statement, which `store/dataapi` already waits for and retries. `Wake` invokes the live alias once and
waits until the guard serves, which reads the store first and so resumes the database; `Sleep` removes every warm copy of the function and never touches the database.
The real resume time is open item A2 below.

While the database resumes, real AWS answers a statement with status 400, the code in the `x-amzn-ErrorType` header
(`DatabaseResumingException:http://internal.amazon.com/coral/com.amazon.rdsdataservice/`) and a body that holds only a
message naming the instance. local-data-api puts the code in the body's `__type` instead, which is why the Docker
proofs did not catch that the store read only the body: on 23 November 2026 in eu-west-3 `TestSandboxAuroraResume`
failed after 3.4 seconds with `refused a statement with status 400 (unknown)`. The store now reads the header first,
cut at the first `:` and keeping the part after the last `#`, and falls back to the body's `__type`. It retries only
an exact `DatabaseResumingException`, with backoff from one second up to eight, inside the resume budget, and gives
`ErrResuming` once the budget is spent. Other failures keep their cause: the unreachable error wraps `ErrUnreachable` and the client error (`errors.Is` and `errors.As` both work), and its sentence names the connection and the kind of failure only, never the URL, headers, credentials or SQL. A dial or DNS failure (on any call), a lost reply to a read (a SELECT without INTO, nextval or setval) or to BeginTransaction, and a 503 `ServiceUnavailableError` or 504 `DatabaseUnavailableException` on a read or BeginTransaction are sent again: at most 3 sends inside 5 seconds, with jittered backoff of a fifth of a second, then two fifths. The resume wait keeps its own budget and is not capped by those 5 seconds. A write, commit or rollback that was sent and whose reply was lost is never sent again; it wraps `ErrOutcomeUnknown` (`outcome unknown: ...`). The budget is 60 seconds unless the dataapi connection in
`config/connections.ts` sets `resumeBudgetSeconds`, a positive whole number of seconds with no upper bound (the Lambda
function timeout caps the wait); the guard refuses any other value when it starts, naming the connection and the
setting. Real resumes took 15.9, 18.7, 19.8 and 32.7 seconds; the last, a fresh cluster's first resume, came within
2.3 seconds of the earlier 35 second budget, so the owner raised the default and made it configurable. Every other answer is refused at once, naming the connection, the status and
the code, never the message. `TestTheRealAWSResumingAnswerIsRetriedUntilTheStatementRunsOnce` and
`TestTheRealAWSResumingAnswerPastTheBudgetGivesErrResuming` feed the captured answer word for word.

### Front desk store

The front desk is one DynamoDB table per environment (`runtime/internal/drivers/aws/frontdesk`), on-demand billing,
keyed by scope and name. Every write is a conditional write, every read is strongly consistent and checked against the
guard's clock, so an item is gone at its expiry whatever the table's TTL sweep lag. It passes the one conformance suite
in `runtime/internal/store/conformance/frontdesk` unchanged, on the in-process fake and on the emulator.

An item whose expiry has passed but which the sweep has not removed reads as absent, a put with only-if-absent writes
over it and an increment starts again from zero, so the sweep lag never shows an expired item
(`TestExpiredButUnsweptItemsAreAbsent` on the emulator). Every key carries its tenant: the desk refuses a key with an
empty tenant before any call, on DynamoDB, in the process and in the run database, and the guard scopes every wake
claim, repeat and status card under the run's tenant, read from `BAORI_TENANT` and `default` when unset
(`TestOnAWSDeskItemsCarryTheRunTenant` on the emulator). Two tenants with an item of the same kind and name each read
only their own (`TestTenantsNeverMeetOnTheDynamoDesk`).

### Invocation ceiling and streaming

A Lambda invocation lasts at most 15 minutes, the timeout the driver sets. Callers who wait follow B25: an answer
within about 25 seconds in the same call, then a streaming address for one long answer through the function address of
the live alias, up to the 15 minute ceiling. Work longer than that parks and continues in the next invocation (split
rule 3).

Every `Deploy` gives the live alias its function address with `InvokeMode` `RESPONSE_STREAM` and `AuthType` `AWS_IAM`.
An address already there with another sign-in or invoke mode is set back to those, never reused as it is, and no
deploy adds a resource policy for it, so only identities of the customer's own account that hold
`lambda:InvokeFunctionUrl` can open it (`TestAC10EveryDeployLeavesTheLiveAliasItsStreamingAddressSignedWithIAMAndOpensItToNobodyElse`).

The image's bootstrap (`runtime/cmd/bootstrap`, with the Runtime API loop in `runtime/internal/drivers/aws/lambdart`)
sends a function address request (payload 2.0 from a `lambda-url` domain with an IAM caller) to the guard on the
loopback and streams the guard's answer back with the Runtime API's streaming response protocol: one chunked answer in
`streaming` mode, a JSON prelude with the guard's status, headers and cookies, eight NUL bytes, then the body as it
comes. A request through the API Gateway HTTP front door (payload 2.0 from an `execute-api` domain, told apart from a
function address request by its `requestContext`, never by the version) goes to the guard on the loopback under the
same header and caller-address rules, and comes back buffered as a payload 2.0 answer with the guard's status,
headers, cookies and body (base64 for a body that is not text), since an HTTP API does not stream. A front door answer
over Lambda's 6 MB buffered limit is an invocation error (`Baori.SizeLimit`), never a cut-short body, and a guard
that cannot be reached gives 502 with a fixed body. Only the driver's own warm-up ping (`{"baori":"wake"}`, sent by
`Driver.Wake`, by a deploy and by a rollback) gets the image's fixed answer, and only once the guard serves, which it
does after it has read the store and armed its schedules. A guard that ended or does not serve within 50 seconds answers
the ping with `Baori.GuardNotReady`, and a copy whose guard ended stops after the call in hand, so the next call starts a
new one. A deploy and a rollback send the ping without waiting for it, with the `lambda:InvokeFunction` right the deploy
already has, so schedules start though nobody calls the agent. A paused run database therefore fails no deploy: AWS sends
the ping twice more when the guard was not ready, and one AWS does not take is a warning in the deploy's log. Any other invocation no handler knows, a payload 1.0 event or one that
is not JSON included, is answered on the Runtime API's error path as `Baori.UnknownEvent`, never 200, and its
top-level keys (never their values) are logged. The proxy drops the caller's AWS signature and hop-by-hop headers; a caller sends its guard key as
`Baori-Authorization: Bearer <key>`, which the bootstrap hands to the guard as `Authorization`. Through the front door, which carries no IAM signature, the caller's own `Authorization: Bearer <key>` (what every Baori client sends) is passed on too, and `Baori-Authorization` wins when both are sent. It sets
`Baori-Caller-Address` to the caller's source address, and the guard treats a loopback call carrying it as a remote
caller, counted under that address (`runtime/internal/proxied`), so no caller of the address gets the powers of a
caller on the guard's own machine. A request path that does not start with `/` is refused, so no request leaves the
machine. Any other proxy an operator puts on the guard's loopback must set or remove `Baori-Caller-Address` and `Baori-Caller-Host` itself,
since a client there could otherwise choose the address it is counted under.

**The control event.** One more event is known: `{"baori":"control",...}` (`runtime/internal/controls/gateevent`), which the driver sends to do on the run database what the connector cannot, as it holds no database credential: raise or release an emergency stop, wake the database, or read what waiting runs need. The bootstrap runs `guard controls event` for it, on the store the image declares, and answers what that prints. Only a direct invoke carries it, and AWS allows that to the deploy role and the function's own role. The same bytes in a request, a WebSocket message, a queue record or a schedule are that carrier's content. An event that names an unknown control, or a release that does not say a person signed it, is `Baori.ControlRefused` before the guard runs; one the guard could not do is `Baori.ControlFailed`, with no detail.

A stream that fails after its first byte ends with Lambda's error trailers, a fixed type and sentence only, never the
guard's own error text. The bootstrap ends a stream cleanly 2 seconds before the invocation's deadline and once it
reaches 20 MiB, both with those trailers. A caller of a function address does not see the trailers, so an answer is
complete only when the run's own terminal event arrived; a stream that ends without it was cut off. AWS documents a
size limit and a bandwidth limit for streamed responses; the real figures and how a stream ends at the ceiling are
open item A8. A fake Runtime API that refuses what Lambda refuses holds the protocol
(`runtime/internal/drivers/aws/lambdart`); it was written from AWS's documentation, not checked against real Lambda.

### WebSockets

The environment has an API Gateway WebSocket API whose `$connect`, `$disconnect` and `$default` routes reach the live
alias, on a `live` stage that deploys every change. Event bodies over 8192 bytes go as references (`stream.MaxInline`),
under the API Gateway frame limit. The idle limit, the connection limit and the heartbeat that keeps a connection are
open item A4 below; the broadcaster itself is workstream F's `drivers/aws/broadcast`. The image's bootstrap
(`lambdart`) answers the route events: `$connect` gets 200 without calling the guard, since the subscribe message
carries the run's ticket the guard checks; `$default` posts the message body (decoded when API Gateway sent it base64)
to the guard's `/api/streams/websocket/messages` with `X-Baori-Connection-Id` set from the event's
`requestContext.connectionId` alone, never a value the client wrote, and answers the guard's status, or 502 when the
guard cannot be reached; `$disconnect` gets 200 and forwards nothing, since API Gateway delivers it only best effort and
the broadcaster forgets a connection when posting to it says it is gone. The path and the header are one contract in
`runtime/internal/drivers/aws/socketroute`, which both sides read. Any other route key is an unknown event.

### One-time and repeating wakes

Wakes are EventBridge Scheduler schedules in the environment's own schedule group, armed through
`runtime/internal/wakes/eventbridge`: a one-time wake is an `at()` schedule that deletes itself after it fires, a
repeating wake is a `cron()` schedule. Each schedule is named from its wake id, which the wakes package makes from the
run or approval, so arming the same wake twice keeps one schedule. A one-time wake settles the store when it fires, so a
late firing after its run finished does nothing. Every schedule invokes the live alias even while no copy runs, so the
approval expiry, the agent schedules and the syncs fire with the runtime process stopped (proven on the emulator).

When a schedule fires, the image's bootstrap (`lambdart`) recognises the wake by the shape the wakes driver writes
(only `kind`, `name`, `at` and an optional `step`, with kind `sweep` or `route`; an HTTP or WebSocket event whose body
looks like one is never read as a wake) and runs the guard's own `guard wake` command with the same mode, plans,
entries, worker and store flags as `serve`, the payload as `--wake` and the invocation's time left as `--time-left`.
The guard's wake handler claims each wake by its route and time, so a wake delivered twice does its work once. A
handled wake answers `{"wake":"handled"}`; one the guard did not handle is answered on the Runtime API's error path as
`Baori.WakeFailed`, so the scheduler's retry policy delivers it again. `guard wake` opens the store `serve` holds: the bootstrap reads the compiled store choice the image carries (`/var/task/store.json` and `/var/task/connections.json`, which an agent image built with a declared store carries) and gives both the same `--store-config` and `--connections`, with `--wakes eventbridge` when the function has its `BAORI_WAKES_GROUP` setting. The Data API connection reads its database secret from Secrets Manager through its `secretArn`, never from an argument. `deploy --target aws` refuses a project whose `config/store.ts` does not name a dataapi connection, before it calls AWS (code `deploy-no-durable-store`); an image that still has no store choice runs on `--store memory`, logs one line naming the fix and arms nothing outside. A7 times the scheduler's lateness from Lambda's `START`
line until a sandbox run times the wake's own work.

### Queue

The AWS driver has no queue in this change: SQS with dead-letter queues is out of scope (the scope cut ruled with the
High Table), and every wake goes through the scheduler, whose retry policy keeps an undelivered wake for an hour with
five retries. A queue is a later item.

### Secret store

Secrets Manager holds each environment's secrets under the path `baori/<environment>`. Since the swappable cryptography change it also holds the server's own keys, one secret per key under `baori/keys/<environment id>/`: see [the folder of the server's keys](#the-folder-of-the-servers-keys). Attach creates the memory key
once, as 32 random bytes in 64 hex digits, with an idempotency token derived from its id, so a retried attach never
makes a second secret and never replaces the key. A re-attach restores a memory key that is scheduled for deletion. The guard reads secrets through `secrets.Source`
(`runtime/internal/drivers/aws/secrets`), selected by `runtime/cmd/guard/storewire` on AWS. No value is logged, put in
an error or returned.

#### The folder of the server's keys

Each new environment keeps the keys its guard makes for itself in a folder of its own, `baori/keys/<environment id>/`. Attach tells the
function the folder in its setting `BAORI_KEYS_PATH`. The environment's own role may create, tag and read secrets in that
folder and in no other. It also has `secretsmanager:ListSecrets` on `*`, because AWS cannot limit that action to a name
prefix: it returns names and tags, never values. The role cannot put, update or delete a key.

- **A deploy never moves keys.** An environment made before this has no `BAORI_KEYS_PATH`, and an attach or a deploy adds
  none. Its guard reads its keys where they are: right under `baori/keys/`, or under `baori/keys/<name>/` when you had set
  `BAORI_ENVIRONMENT` by hand. A guard that cannot find its key can read nothing it stored. For the same reason, never
  change `BAORI_KEYS_PATH` on a function that has served, nor `BAORI_ENVIRONMENT` on one that has no `BAORI_KEYS_PATH`.
- **A second older environment is refused.** Environments without the setting share `baori/keys/` in one account and
  region. The first one works; the guard of the next does not start. `baori deploy` then says that the function answered
  with an error, and the log group `/aws/lambda/<environment id>` holds a line with `start-up refused` and
  `key s1:env-live in the store is not the key in the environment`. It never served, so it stored nothing: add `BAORI_KEYS_PATH` with the value `baori/keys/<environment id>` to its function, as
  [live mode](#live-mode) says a variable is added, and deploy a new image.
- **An older function on the environment's own role.** Before this, that role had no right to any key folder, so its guard
  is refused by AWS when it opens the key store. It has no keys either: add `BAORI_KEYS_PATH` in the same way. The
  attach of the next `baori deploy` gives the role its rights; at a location gate, attach the environment again first.
- **An older function on the shared runtime role** keeps its keys and its rights. That role still reaches all of
  `baori/keys/`. Removed and attached again it gets a new, empty folder, while its data may be sealed under a key made
  since its first start. Its guard then does not start, and nothing is lost: the line with `start-up refused` in its log
  group names each missing key, the folder that lacks it and what to do. Copy the secret of each such key, its binary
  value and its tags, from `baori/keys/` to that folder with your own AWS rights, under the same last part of the name,
  then deploy a new image. A new environment holds no data, so it starts with an empty folder. Baori does not copy the
  keys for you yet (TD-01MB5GRN58GBEB5GATPQ85ZC6K).
- **A removal deletes no key.** `Remove` and the gate's `running.remove` keep the folder, as they keep the memory key, and
  no role of Baori's function may delete it. Delete the secrets yourself once the run database is gone for good.

### Object store lifecycle

Each environment has one S3 bucket, tagged, with the lifecycle rules the customer chose. With none chosen, unfinished
uploads are dropped after 7 days and run folders under `runs/` move to infrequent access after 30 days; no object ever
expires by default. The driver never deletes a bucket or an object. How long a rule takes to act on real S3 is open item
A5 below.

### Account concurrency limits and reserved capacity

`ApplyScaling` caps the function's lanes with reserved concurrency and keeps `Reserved` copies of the live alias warm
with provisioned concurrency; zero reserved lets every copy sleep. The account's concurrency limit is shared by every
function in the region, so lanes are taken from it. The real account limit and how provisioned copies behave under load
are open item A3 below.

## How the methods behave

| Method              | What the AWS driver does                                                                                                                                                                                                                                                                                                                                                                                                                             |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `VerifyAccess`      | Signs in through STS and simulates every needed action with IAM, the four role writes with the `baori-boundary` permissions boundary named and the nine repository-scoped ECR rights on the base image's repository; the missing ones are listed. A grant that lets the deployer write a `baori-*` role without that boundary is refused. The root user, and a principal allowed every right on every resource (`*` or `iam:*` on `*`), is accepted. |
| `CreateLocation`    | Creates the runtime role and the scheduler role for the account and region, tagged, with the `baori-boundary` permissions boundary, and attaches it to a role made before it, naming each role it attaches to.                                                                                                                                                                                                                                       |
| `AttachEnvironment` | Creates the bucket and lifecycle, the desk table, the memory key, the function, both APIs and the group; see below.                                                                                                                                                                                                                                                                                                                                  |
| `Deploy`            | Checks the cosign signature with `imagesig` before any call, publishes the image as a version and points the live alias.                                                                                                                                                                                                                                                                                                                             |
| `ApplyScaling`      | Lanes are reserved concurrency, `Reserved` is provisioned concurrency on the live alias, `MemoryMB` is the memory.                                                                                                                                                                                                                                                                                                                                   |
| `Wake` / `Sleep`    | Invokes the live alias once and waits for its guard / removes every warm copy.                                                                                                                                                                                                                                                                                                                                                                       |
| `Schedule`          | Arms the wake in EventBridge Scheduler under its name; `Unschedule` deletes it, one already gone counting as deleted.                                                                                                                                                                                                                                                                                                                                |
| `Pause` / `Stop`    | `ErrNotSupported`: pausing one agent or run is a B7 control the runtime console applies in the run database.                                                                                                                                                                                                                                                                                                                                         |
| `EmergencyStop`     | Caps the function at 10 lanes, never above the cap already set, and removes warm copies, so the console, its sign-in and its controls stay reachable. It raises no flag; `RaiseStop` does.                                                                                                                                                                                                                                                           |
| `Health`            | Reads the function and its alias without invoking anything.                                                                                                                                                                                                                                                                                                                                                                                          |
| `Metrics`           | Reads the function's memory and lanes cap without invoking anything.                                                                                                                                                                                                                                                                                                                                                                                 |
| `EstimateCost`      | Works an estimate out from the us-east-1 list prices, whatever the region, and the scaling, always labelled `estimate`, rounded to the cent, with every assumption in its basis; lanes are a cap and add no cost, which the basis says; deploy's estimate line names the prices.                                                                                                                                                                     |
| `Inventory`         | Lists every resource tagged `baori:managed` through the tagging API.                                                                                                                                                                                                                                                                                                                                                                                 |
| `Remove`            | Deletes the group, both APIs and the function, trying each even when one fails; keeps every piece of data.                                                                                                                                                                                                                                                                                                                                           |

Every call retries only throttling and server errors, with capped exponential backoff and full jitter
(`runtime/internal/drivers/aws/call`), and every create is idempotent: an idempotency token where the service has one
(Secrets Manager, the schedule group), a conditional write on DynamoDB, and a find-by-name or a conflict counted as
created everywhere else. In a test run every client refuses any endpoint that is not localhost or a loopback address,
so CI never reaches real AWS.

## After an upgrade

Do these once for an install made before this version. Each is needed only where it says.

1. **Every existing install grants its rights again.** Replace the scoped policy and the `baori-boundary` policy with the
   output of `go run ./cmd/awspolicy`, as [the rights the customer grants](#the-rights-the-customer-grants) says, then
   deploy or attach the environment again. Until then a deploy names the rights it lacks, a stop from the console is held
   by its flag alone, and `sleep.set` is refused.
2. **Every environment is claimed.** Its next deploy is refused as `deploy-environment-unclaimed` until one deploy runs
   with `--claim-environment`. See [whose environment it is](#whose-environment-it-is).
3. **A location gate that attached environments gives Egret its access.** A present person sends one signed
   `egret_access.restore`. Until then the gate refuses every operation of Egret's key, the emergency stop included. A
   person's own stop works.
4. **A location gate learns which environments are no production.** One attached by an older gate counts as production,
   whatever its name. A present person attaches each test environment again with `production: false`. Until then Egret
   may not remove it, and a key without a present person may ask nothing there. Attach every other environment again
   too, so its runs are told when a release is pulled.
5. **A location gate checks images.** Set `BAORI_IMAGE_KEY` on the connector, or every deploy at the gate is refused as
   `gate-image-key-missing`.
6. **An older environment whose guard cannot open its key store gets a key folder.** This is one whose function runs as
   its own role, `<environment id>-role`, or one that does not start because another environment of the same account and
   region holds the shared folder. After step 1, add `BAORI_KEYS_PATH` with the value `baori/keys/<environment id>` to
   its function, attach it again when a location gate deploys it, and deploy a new image. Never do this on an environment
   that has served. See [the folder of the server's keys](#the-folder-of-the-servers-keys).

A deployed image also serves on fakes until you turn [live mode](#live-mode) on.

## Whose environment it is

This holds for every driver. An environment's id is `baori`, the company, the environment name and a digest of the
location, company and name. A named application joins that digest as its own part, at the same length, so two
applications of one company share no database, role, queue or secrets path. With no application the id is what it always
was.

Every environment carries two tags on its own resources: `baori:owner`, the named application or else the project name,
and `baori:project`, the project that attached it. An attach reads them before its first write:

- An environment of another owner is refused, and so is the project's own under another application.
- An environment the project already has with no application keeps its id, whatever application is named later.
- An environment made before these tags names no owner. It is refused as `location-environment-unclaimed` until a
  person claims it once. An attachment the location gate recorded goes on under the id it kept.

`baori deploy` gives the project's name as the owner: the one in `.baori/pinned/project.json`, or else the name in
`package.json`. Before the first write, and before an agent image is built or pushed, it checks whose the environment is:

- `--application <name>` (up to 63 lowercase letters, digits and hyphens) gives one application of a company its own
  environment. Give it on every deploy of that application, and to `baori rollback --target` as well.
- `deploy-environment-other-owner`: the environment belongs to another project or application. The answer names it.
- `deploy-environment-unclaimed`: the environment was made before owners. Every environment deployed before this rule
  answers so on its next deploy. If it is yours, run the same command once with `--claim-environment`; its id, runs and
  secrets stay.

At the location gate the location is the application, so two locations never share an environment. A gate that attached
one environment to two locations before this rule keeps a record for each, and a deploy to either is refused as
`location-environment-shared`, naming both. To end it, attach one of them under another environment name, then delete that
location's old record on the gate's volume. The record is the file `location-attached/<name>` in the gate's state
directory, where `<name>` is the SHA-256, in hex, of the location, one zero byte and the environment. The other location
keeps the environment, its runs and its secrets.

The tags come from the tagging API and from the environment's own role, which that API does not list. They are never
copied from the location's shared role.

## Live mode

A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment: no model and no vendor is
called, and nothing real is sent or changed. No deploy sets it, and `baori deploy` has no flag for it. The guard's start
line says which mode it serves in (`mode=fakes` or `mode=live`), so read it in the log before you trust an answer.

Set it on the Lambda function of the environment, among its environment variables. Two things to know first:

- **Add it, do not replace the rest.** `aws lambda update-function-configuration --environment` replaces the whole set.
  Read the variables the function has and send them all back with this one, or add the one line in the Lambda console.
- **It works from the next new release on.** The front door calls a published version, and a published version keeps the
  settings it was published with. Set it, then deploy an image with a new digest: the deploy copies every variable the
  function holds into the new version. Deploying a digest that is already published gives that version again, with its
  old settings. A rollback also goes back to the settings of the version it goes to.

## Deploy, pinned versions and rollback

Each signed image becomes a published Lambda version whose description is its digest; publishing the same digest again
gives the version it already has. Versions are never deleted, so a version a run pins is always kept and listed in
`Release.Kept`, and a waiting run goes on on it ([below](#a-waiting-run-continues-on-its-own-version)). A rollback goes only to a release you name from the kept record, never to a version because a run waits
on it. `Remove` refuses with `ErrPinned`, how many runs are not finished and when the oldest started, since the
function's versions go with it. When nobody can say, it refuses too.

Before it publishes a version, a deploy puts the release digest in the function's settings as `BAORI_RELEASE_DIGEST`.
Each run then records what it started on: the release digest, the function version and the schema version of the store.
An update never changes them. A run from before this has none of the three and is counted as unrecorded. The gate, and
`baori deploy`, ask the environment's own guard which releases runs that are not finished need; `guard pins` prints the
same on any store. The answer holds release digests, counts and times only, at most 100 releases, never a run. If the
guard cannot answer, a deploy goes on and names no kept release, since a deploy may be what repairs that guard.

For the project agent image (below), rollback needs no rebuild (change 01M8HT3D7RWRDKE506V8H6E9JV, 28 November 2026,
ruling OQ-H). Each deploy writes `.baori/releases/aws-<environment>.json` in the project, newest 10 releases, each with
its image digest, the customer-signed payload and signature, and the release-signed runtime pin bundle. `baori rollback
--target aws [--digest <digest>]`, with the deploy's `--account`, `--region`, `--credentials` and `--sign-key`
(rollback is its own command by AF-D122 and AF-D164), reads it and calls the Go deploy step with `--rollback-kept --image-key <the
.pub beside --sign-key> --root <project> --rollback-digest <picked digest>` and no build, push or sign step. The default target is the digest that was live before the last deploy, fixed until the next deploy, so two
rollbacks go to the same release and an interrupted rerun ends on the same image. The file is untrusted. Before any
cloud call Go checks every kept release again: the customer signature with the customer's own `--image-key` (never the
`publicKey` the record carries), the pin bundle against the release key, and the bound runtime digest. A release
that does not verify refuses the rollback, as does a rollback past a release whose record says its schema step was not
additive (`migration.breaking`; a deleted flag cannot be detected, because the record is not signed, so the refusal is
exact for honest records only). The schema refusal works only once the pin carries a schema: no deploy records a
migration level today, because the Go deploy step's `--print-pin` names none yet, so the refusal does not fire on any
real record until TD-01M8J666415WVVQWEGWEMKMX3A is closed. `RollbackTo(ctx, env, digest)` points the live alias at the kept Lambda version whose
description is that digest, changes nothing when the alias is already there, and refuses with the recovery steps when
that version is not held. `baori deploy` then deploys the kept image again. With no release kept the answer is `Run baori deploy`. The same file shape is used on the
other targets.
An older guard still reads runs that carry the new optional `delivery` field.

## Remove and an attach that fails part way

`Remove` tries every running piece, the schedule group, the front door, the WebSocket API and the function, even when
one of them fails. It then gives what it stopped and the data it kept, and an error matching `driver.ErrNotStopped`
that names each piece it could not stop and why. A piece already gone counts as stopped, so running `Remove` again
finishes what a failure left. It keeps the bucket, the desk table, the memory key and the run database, lists as kept
only the table and memory key that exist, and refuses with `ErrPinned`, touching nothing, while a run is not finished.
Finding an API by name reads every page of the account's APIs, so an account with many environments loses none.

`baori deploy --target aws --account <id> --region <name> --environment <name> --remove` takes an environment and the
connector beside it away by the same rules. It finds the environment by its tags and never attaches it first, so a name
that is not there is `deploy-environment-not-found`. While runs are not finished it is `gate-runs-waiting`, with how many
and since when. Nothing forces it: let the runs finish, or end each one in the console. A run that starts while the schedules and
doors are taken away is found before the function goes: the answer is the same, the function stays, and the same command
finishes the removal later. The project's own record,
`.baori/releases/aws-<name>.json`, goes too. The record a location gate keeps of an environment it attached is the gate's own and
stays: ask the gate for `running.remove` as well, which finds nothing left to stop and drops its record.

A location gate removes an environment with `running.remove`. Egret's key may remove any environment but production; a
present person's key removes production. An environment attached by a gate from before it noted production counts as
production, whatever its name, until a present person signs one attach that says it is not; an attach another key signs
never lowers that mark, and is `location-needs-person` when the environment is production. The answer names what stays: the run database, the bucket, the secrets path, the
queue and its dead-letter queue, the log group, the images, and the desk table and memory key that exist. Removal then
drops the gate's own record of the environment, so its name can be attached again. The runs in the kept database are then
read by the environment attached under that name.

`AttachEnvironment` undoes nothing when a step fails: an attach run again on a working environment must never tear it
down. It gives the environment's reference with the error instead, and `Remove` on that reference stops whatever the
attach made. The sandbox and emulator tests register their `Remove` before attaching and fail when it leaves a piece.

This is why the real-AWS sandbox run of 24 November 2026 left the function and both APIs of
`baori-baori-112411-sandbox-df176ac9` and `baori-baori-112411-sandbox-905ddcb7`, and no schedule group. Those two
environments were attached in the 11:00 UTC hour (their names keep the month, day and hour), before
`apigateway:TagResource` was added to `Needed()`. The attach made the function and both APIs, API Gateway refused the
tagged WebSocket stage, and the attach returned before its last step, the schedule group. The test then failed before it
registered its cleanup, so `Remove` never ran. A `Remove` error would not have shown either, since the cleanup discarded
it, and `Remove` stopped at the first piece it could not stop. `TestRemoveCarriesOnPastARefusedPieceAndNamesEachOne`,
`TestRemoveRunAgainFinishesWhatARefusalLeft`, `TestRemoveCleansUpAnAttachThatFailedPartWay` and
`TestRemoveFindsTheAPIsOnALaterPage` prove each path on the layer 1 fake, and
`TestRemoveCleansUpAPartWayAttachOnTheEmulatorAndRunsAgain` proves a part-way attach removed twice on Floci.

`baori deploy --target aws` runs `driver.ForDeploy` with the customer's own credentials, read from the source
`--credentials` names (`env`, or `env:<PREFIX>`):

```sh
baori deploy --target aws --credentials env:<PREFIX> --account <12-digit id> --region <name>
```

The CLI builds the Go command's argument list per target in one function (`argsOf` in
`packages/baori/src/cli/deploy/deploy-command.ts`): `--credentials` goes through unchanged as a reference, never a value,
and `--account` and `--region` reach `runtime/cmd/deploy` as given. Before anything is checked or run, it refuses
`--target aws` without `--account` or `--region`, and either flag with another target (`deploy-flag-for-target`), and
`--state` with `--target aws` (`deploy-aws-state`): AWS keeps what deploy made in the account, tagged with the
environment, never in a local file. `packages/baori/test/cli-deploy-aws-args.test.ts` runs the built list through the Go
command's own flag parser.

`baori deploy` only sets up the target; it never runs a release (change 01M8C40D2S6ANM5SDXQ5VNPSYS, 26 November 2026, AF-D106, AF-D164). The release flags `--image`, `--payload`, `--signature` and `--rollback` are gone and are plain unknown options. Their six image-check codes (`deploy-unsigned`, `deploy-tag-only`, `deploy-signature-unreadable`, `deploy-payload-digest`, `deploy-cosign-failed`, `deploy-wrong-key`) are retired from the catalog. A release reaches the server with `baori release` on the runtime road.

Since change 01M8DZFD8RPKMQGFRDA1JAXWTV (27 November 2026), `baori deploy` also takes `--to <runtime address>` (required
unless `--estimate`) and `--presence-key <file>` (needed only when no trust policy is held yet). It enrols the first trust
policy, and the CLI passes `--first-policy-digest sha256:<64 hex>` to `runtime/cmd/deploy`. `--key` is gone too: the
runtime pin is checked with Baori's release key embedded in deploy, so `--key`, `--image`, `--payload` and `--signature`
are unknown options (`deploy-bad-flag`). `runtime-pin.json` and `release-key.pub` are filled: they hold the runtime this
version installs and the public half of Baori's release keys.

The connector settings are the same as on a server: `BAORI_TRUST_POLICY_DIGEST`, `BAORI_EGRET_ORIGIN`, `BAORI_BRAND` and
`BAORI_RUN_LOG_DIR` (see [the server driver](server.md#server-settings)). On Lambda the run log folder is per instance.
Known gap: nothing installs a connector on AWS yet, so these settings have no reader there until it does.

## The project agent image

Since change 01M8H38H04P9R43F3F1S7BHCNW (28 November 2026), the function no longer runs the bare runtime image. It
runs the project's own agent image, built FROM the pinned runtime, so it holds `.baori/plans`, `entries.json`,
`tools.json`, `store.json` and `connections.json`, and scheduled wakes find the project's store. `--image` is a flag of
`runtime/cmd/deploy` again, for `--target aws` only, and only as `repository@sha256:<64 hex>` with its payload,
signature and public key; `--payload` and `--signature` stay unknown.

```sh
baori deploy --target aws --credentials env:<PREFIX> --account <12-digit id> --region <name> \
  --to https://<your runtime address> --sign-key <cosign private key file>
```

The flow, in this order, and every check runs before any build, push or cloud change, so a stopped deploy is safe to
run again:

1. **Prerequisites.** The CLI checks that docker and cosign run, that the `--sign-key` file and the `.pub` beside it
   exist, and that `BAORI_AWS_BASE_IMAGE` is set. Each refusal is one sentence (`deploy-prerequisite`) ending "Nothing
   was built, pushed or changed." A CI deploy needs docker and cosign on the runner too.
2. **Rights.** `runtime/cmd/deploy --print-pin` runs VerifyAccess first. A missing right is refused
   (`deploy-access-missing`) naming each right, with the scoped policy printed, before anything else.
3. **Build FROM the pin.** The CLI builds the agent image FROM the runtime digest the release pins (checked with
   Baori's release key). The build refuses (`deploy-image-fields`) when `store.json` or `connections.json` hold a field
   outside their names-and-endpoints schema, and no `.env*` file enters the build context. A symbolic link anywhere
   in the carried `.baori` files is refused (`deploy-image-link`) before anything is copied, and the copy follows no
   link, so a link cannot carry a `.env` or credentials file into the image.
4. **Push to the customer's ECR.** `--push` proves the image's layers start with the pinned runtime's layers (a label is
   never proof), fetches an ECR token with `ecr:GetAuthorizationToken` and pushes through the Docker Engine API. The
   token stays in that process's memory: never in a docker config file, argv, a child environment, a log or the CLI.
   It answers the pushed manifest digest, never the local image id.
5. **Sign.** The CLI signs that pushed digest with `--sign-key` (`cosign sign-blob`) over a simple-signing payload that
   also binds the pinned runtime digest under `baori.runtime-digest`. The temporary payload and signature files are
   removed afterwards, also on Ctrl-C. The private key never leaves the CLI and is never printed.
6. **Deploy by digest.** `--image <repository@sha256:...>` with `--image-payload`, `--image-signature` and
   `--image-key <the .pub>`: deploy checks the customer signature and that the bound runtime digest equals the pin, then
   creates or updates the function from that digest, never a tag. It reads no local engine, so it works from CI.

The two keys are never interchangeable: the runtime pin is checked only with Baori's release key, the agent image only
with the customer's key.

`BAORI_AWS_BASE_IMAGE` names the customer's own ECR repository (`<account>.dkr.ecr.<region>.amazonaws.com/<name>`),
where the agent images are pushed. A tag in it is refused; a digest in it must equal the pin.

### Push rights and the re-grant

Pushing needs rights the deployer did not hold before. `driver.ScopedPolicy` now holds `ecr:GetAuthorizationToken`
alone on `*` in the `RegistryAuthorizationToken` statement, and on the base image's repository ARN only the five push
rights (`ecr:BatchCheckLayerAvailability`, `ecr:InitiateLayerUpload`, `ecr:UploadLayerPart`,
`ecr:CompleteLayerUpload`, `ecr:PutImage`) beside Lambda's pull rights (`ecr:BatchGetImage`,
`ecr:GetDownloadUrlForLayer`). No delete, lifecycle, replication or tag right is granted. The two repository policy
rights `ecr:GetRepositoryPolicy` and `ecr:SetRepositoryPolicy` stay, because Lambda requires the caller that creates a
function from an image to hold them; they are the only policy rights. The AWS pages this follows, read on
28 November 2026:

- [GetAuthorizationToken](https://docs.aws.amazon.com/AmazonECR/latest/APIReference/API_GetAuthorizationToken.html):
  the call names no resource and returns a token valid for 12 hours.
- [Pushing an image, IAM permissions](https://docs.aws.amazon.com/AmazonECR/latest/userguide/image-push-iam.html): a
  push to one repository needs `CompleteLayerUpload`, `UploadLayerPart`, `InitiateLayerUpload`,
  `BatchCheckLayerAvailability`, `PutImage` and `BatchGetImage` on the repository ARN, and `ecr:GetAuthorizationToken`
  on `*` in its own statement.
- [Create a Lambda function using a container image](https://docs.aws.amazon.com/lambda/latest/dg/images-create.html):
  the creating caller needs `ecr:SetRepositoryPolicy`, `GetRepositoryPolicy`, `BatchGetImage` and
  `GetDownloadUrlForLayer` on the repository.

**Existing installs must re-grant.** An install granted before this change lacks the token and push rights. Its next
`baori deploy --target aws` stops before any build, push or AWS change, names each missing right and prints the
policy; the running function keeps serving its earlier image. Print the new policy with
`cd runtime && go run ./cmd/awspolicy --account <account> --repository <ECR repository ARN> --deployer <the deploying
role's ARN>`, replace the deployer's granted policy with it, wait a few minutes for IAM to apply it, then deploy again.

### Keeping images

Each deploy adds one agent image to the customer's repository, and the customer pays its storage. Baori sets no ECR
lifecycle rule and asks for no lifecycle right, and offers no setting for it.

`baori deploy --target aws --images`, with the account, region and environment of the deploy, says for each image the environment ran: needed by the live version, needed by a run that is not finished, needed for a rollback, or safe to delete. The rollback window is the newest 10 published versions and the last 5 releases in `.baori/releases/`. It reads the function, its own guard and that file. It never reads or writes the registry, needs no new right, and deletes nothing: you delete an image yourself. When the guard cannot answer, a run names no release, or that file cannot be read, no image is called safe. An image that was pushed and never deployed is not listed.

**Warning.** The rule below counts images and knows nothing of runs. It can remove an image that a waiting run or a rollback needs, and that run then stays parked with `version-unavailable`. Read `--images` first, and prefer deleting by hand while runs may wait longer than five releases.

A rule the customer can set, keeping the
last five agent images (all are tagged `agent-...`):

```json
{
  "rules": [
    {
      "rulePriority": 1,
      "description": "Keep the last five Baori agent images",
      "selection": {
        "tagStatus": "tagged",
        "tagPrefixList": ["agent-"],
        "countType": "imageCountMoreThan",
        "countNumber": 5
      },
      "action": { "type": "expire" }
    }
  ]
}
```

It keeps the live image and the ones pushed before it, so an earlier commit's image is still there. Never let a rule
expire the digest the function runs: a count rule counts pushes, so five pushes that never deployed would push the
live image out; raise the count, or redeploy, before that. Turn on tag immutability for the repository so a tag is
never moved to another image. See the AWS pages on
[lifecycle policies](https://docs.aws.amazon.com/AmazonECR/latest/userguide/LifecyclePolicies.html) and
[tag mutability](https://docs.aws.amazon.com/AmazonECR/latest/userguide/image-tag-mutability.html) (not re-read for
this change; check the current rule format there).

### Branch invocations

On Lambda, a parallel group sends its branches to their own invocations (change 01M8HT3D7RWRDKE506V8H6E9JV, ruling
OQ-A, which supersedes OQ11 for building). A server keeps one process. Each branch is an asynchronous self-invoke:
`POST /2015-03-31/functions/<function name>/invocations?Qualifier=<version>` with `X-Amz-Invocation-Type: Event`,
signed with Signature Version 4 through the endpoint seam, and the keyed wake `branch-<run>-<pathkey>-<n>` as its body.
Lambda answers 202. The qualifier is `AWS_LAMBDA_FUNCTION_VERSION`, the published version the parent invocation runs,
so a branch runs the parent's exact image even while a deploy or a rollback moves the live alias (decision of 29
November 2026, which refines the "unqualified ARN" of OQ-A and OQ-C). When Lambda names no version the qualifier is left
off. The function's own execution role carries one statement, scoped to its own ARN and its own versions
(`<function ARN>:*`), and to no other function:

```json
{
  "Sid": "BaoriBranchSelfInvoke",
  "Effect": "Allow",
  "Action": "lambda:InvokeFunction",
  "Resource": [
    "arn:aws:lambda:<region>:<account-id>:function:<function-name>",
    "arn:aws:lambda:<region>:<account-id>:function:<function-name>:*"
  ]
}
```

Each deploy sets the asynchronous event configuration of the version it published with
`PutFunctionEventInvokeConfig?Qualifier=<version>`: `MaximumRetryAttempts` 2, so Lambda retries a crashed branch twice.
A version published before this change keeps Lambda's default, which is also 2 retries. The deployer needs
`lambda:PutFunctionEventInvokeConfig` for it. A branch start is claimed once per (run, group, branch) under a lease, so a duplicate delivery changes nothing
and a retry after a crash resumes from the saved record. While that claim or lease cannot be read the branch runs nowhere:
the run stays running and looks again later, which can cost one short invocation more. At most 16 branches per group get their own invocation; the
rest run in the group's invocation. Each branch costs one more Lambda invocation, which is the customer's cost. Only
read, code, notify, memory, knowledge and nested sequence branches go away; a branch with a gate, write, slow tool, AI
step, research, approval, wait or waitFor stays in the parent. The guard side is in
[the guard's branch invocations](../modules/guard/features/guard-command/technical.md#branch-invocations-and-waitfor-deadlines).

### Deliveries on AWS

A run that a caller asked to deliver (`Baori-Deliver-To`) posts its outcome at least once. Each attempt is a one-time
EventBridge Scheduler wake `deliver-<run>-<n>` that deletes itself after firing (ActionAfterCompletion DELETE), so a
retry ladder leaves no schedule behind. Receivers dedupe on the `Baori-Delivery` header. The first attempt is sent inline at run end when the invocation has at least `split.LowTime` left, with the wake as the fallback, so the wake may send attempt 1 again with the same `Baori-Delivery` id; an owner resend continues the attempt numbers; a secret rotation signs with two secrets in one header while it lasts. See
[the guard's deliveries](../modules/guard/features/guard-command/technical.md#deliveries).

## Emergency stop

`RaiseStop` works in two halves, and the answer names each one.

1. **The flag.** The driver sends the control event, and the environment's own guard writes the stop in the run database. New runs are refused from that moment, running work stops at its next checkpoint, and runs and tickets that arrive are held.
2. **The capacity.** The guard sets the function's reserved concurrency to 10, plus 8 for each run still running, and never above the cap that was there before. When no run is running it lowers the cap to 10. That is enough for the console, its sign-in, the controls and the undo. Every door answers from the flag at once and an event stream is not held open.

| What failed               | What holds                                                                                                                                                            | What to do                                                           |
| ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| The flag                  | The capacity is cut to 10 with the gate's own rights. It is **not** a stop: a new run still starts. The cap from before is kept in the description of the live alias. | Press again. The second press finishes the job and records one stop. |
| The capacity              | The flag holds the stop. The Controls page says the capacity was not lowered.                                                                                         | Press again at the gate, or leave it: every new run is refused.      |
| Putting the capacity back | The stop stays in force, and the page says so.                                                                                                                        | Press Undo emergency stop again.                                     |

A lowering counts as never made only when AWS refused it. After a broken connection, a server error or a throttled call AWS may have made it, so an undo that cannot put the capacity back then keeps the stop in force.

`ReleaseStop` puts the cap back first and clears the flag after it. A person's key releases a stop at the gate, and the operator releases it in the console with Egret unreachable. Egret's key cannot, and a deploy does not. Held runs are then released or cancelled by hand.

**A stop raised in the console** lowers the capacity only when the cap from before is known, as a guard may set its own cap and not read it. With no cap known the flag alone holds the stop, and the page says the capacity was not lowered. If the gate cut the capacity and its flag failed, release the stop at the gate, as the console does not know that cap.

**Existing installs must re-grant.** The function's role needs `lambda:PutFunctionConcurrency` and `lambda:DeleteFunctionConcurrency` on its own function, and the `baori-boundary` policy must allow both on `baori-*` functions. Replace the boundary with the output of `go run ./cmd/awspolicy --account <id> --boundary`, then attach the environment again. Until then the gate moves the capacity with its own rights, and the console's stop is held by the flag alone.

## Ending Egret's access

`egret_access.end` hands a gate back to the customer. Egret or a strict key of the trust policy may ask it. It covers every environment the gate holds, at each of its locations:

1. Each run database is woken once.
2. One a person set to stay awake stays awake, at 0.5 units. Every other one pauses after 300 idle seconds, also when Egret had set it to stay awake. The first call after a pause waits 16 to 33 seconds.
3. Then the gate writes that the access ended. From that moment every operation of Egret's key answers `gate-egret-access-ended`, the emergency stop included, also after a restart.

When one environment fails, Egret's access stays open. Send the request again with the same `idempotency_key` and a new nonce: it goes on after the steps that are done and calls nothing twice. The answer lists each environment of the location asked as `stays_awake` or `pauses_when_idle`, and counts those at other locations.

Then remove Egret's key from `BAORI_EGRET_GATE_KEYS` and start the connector again.

Only a present person can give the access back, with `egret_access.restore`. The gate keeps the state in `gate-access` in the connector's folder. It is written when the first environment is attached. When it is missing or cannot be read, Egret is refused, also for an emergency stop, until a person restores it. So a gate that attached environments before this version needs one `egret_access.restore` before Egret may ask. A person's own keys always work, but in an environment that counts as production only a present person's key does.

## When the gate refuses an operation

A request refused with one of these codes changed nothing.

| Code                                           | What it means                                                                            | What to do                                      |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------- | ----------------------------------------------- |
| `gate-operation-not-offered`                   | The operation is not on the gate's list                                                  | Ask only for one the contract lists             |
| `gate-caller-not-allowed`                      | Egret's key asked for something only a person may ask                                    | Sign it with a person's key of the trust policy |
| `location-needs-person`                        | Production, or an environment whose mark is not known, needs a present person            | Sign it with a present person's key             |
| `gate-egret-access-ended`                      | Egret's access ended, or its record is missing or cannot be read                         | A present person sends `egret_access.restore`   |
| `gate-other-server`, `location-other-location` | The request names another server or location                                             | Send it to the one it names                     |
| `gate-request-expired`                         | It was signed more than 300 seconds ago                                                  | Sign it again                                   |
| `gate-request-replayed`                        | Its nonce was used before                                                                | Sign it again with a new nonce                  |
| `gate-request-old`                             | A newer request already set this, or a release was signed before the stop in force began | Sign it again if you still want it              |
| `gate-idempotency-mismatch`                    | The idempotency key was used for another wish                                            | Sign it with a new key                          |
| `gate-runs-waiting`                            | Runs are not finished, so nothing was removed                                            | Let them finish or cancel them                  |
| `gate-pin-limit`                               | Runs wait on as many older releases as the gate keeps                                    | Keep or cancel one with `pinned_runs.choose`    |

One operation runs at a time in an environment, for at most 60 seconds. An emergency stop goes before every operation that only waits, so it waits for one at most.

## How many older releases may wait

At most 5 releases beside the live one may have runs that are not finished. A deploy that would make a sixth is refused with `gate-pin-limit` before anything changes, and says how many releases, how many runs and since when. The count needs a read of the environment and one question to its guard, so the refusal comes after a cloud read and before the first change. `baori deploy` asks before it pushes the image, makes the location or attaches the environment, and again right before it installs. A rollback and an emergency stop are never held back: also not a rollback to a release whose version AWS no longer holds, which deploys its kept image again, nor the way back a location gate takes after a failed deploy.

A person can answer for one release at a location gate, with a signed `pinned_runs.choose`:

- `keep` lets its runs go on beside one release more. Each keep makes room for one, up to 10 releases. An eleventh is refused whatever is kept.
- `cancel` ends its waiting, parked, queued and held runs as stopped, with the person's name, and sends nothing. A run that is running goes on. A run with a write whose outcome is unknown stays and is named: settle it in the console first. One request goes through 500 runs or a few more, and says when others are left.

Egret may only read the counts. A deploy that cannot read them goes on, as it may be the repair. Runs that name no release count for none.

## A waiting run continues on its own version

A run that waits, for an approval, an answer, a budget or a time, goes on with the function version it started on, also after a deploy or a rollback moved the live alias. The answer still reaches the live version. That version saves it, checks the controls, and then hands the run over: it takes the run's lease, marks the run running and invokes the run's own version once, asynchronously, with `Qualifier` set to that version and the keyed wake `resume-<run>-<version key>-0` as the body. The older version lets the lease go and drives the run from its record. The live version calls no worker for it and saves no step. The same answer sent again hands over nothing more. A hand-over that Lambda refused for a moment, or a version that never started, is tried again by a later sweep. So is a run whose answer was saved while the run itself could not be read or written: the run waits, no other version goes on with it, and the next sweep hands it over. No new AWS right is needed: it is the self-invoke that parallel branches use.

The limits:

- The hand-over happens only when the run's store schema version is the one the store has now.
- When it is not, when the version is gone, or when a person pulled the release, the run stays parked with the reason `version-unavailable` and a sentence. No other version takes it over. The console lists it under Needs you. A person can cancel it.
- Under a control that holds or cancels waiting runs, no version is invoked: the run is held or cancelled as any other.
- A run with no recorded version goes on on the live one.
- The older version reads its own settings and its own image, but the same run database, secrets and connections as the live one.
- A pull reaches the environment's guard through the location gate. If the guard cannot be reached, the pull is kept, the answer is `state-not-writable`, and the same request sent again tells the guard. An environment attached before the gate kept environment names is told only after it is attached again.

On a server, Azure, Google Cloud and DigitalOcean only the plan is pinned.

## How long run folders are kept

A location gate sets one number for an environment with `lifecycle.set`: how many days a run folder is kept after its run is resolved, 14 to 30. The environment's own guard keeps it in its run database. The longer of it and the signed plan's `runFolderDays` counts, and the answer says the days in force. Egret may raise the number; lowering it needs a person's key.

The guard's daily sweep is the only thing that deletes a run folder. No expiry rule is written on the bucket, so a setting deletes nothing by itself. While the sweep cannot read the number it deletes nothing.

On AWS a run folder is on the function's own disk today, not in the bucket, and that disk goes with the copy of the function. So the number changes nothing in the bucket yet.

## Sleep and wake of the run database

A location gate sets how the run database of an environment rests, with `sleep.set`. `pause` sets the least capacity to 0 units with a pause after 300 idle seconds. `stay_awake` sets it to 0.5 units, so the database never pauses and always costs that half unit. Neither moves the largest capacity, and neither keeps a warm copy of the function.

`run_database.wake` and `console.wake` have the environment's own guard read the run database once, which resumes a paused one. The answer comes within 5 seconds and says `waking` or `awake`; it does not wait for the resume. More asks within 60 seconds, or while one is on its way, send nothing. A wake changes no capacity, writes no run and leaves an emergency stop as it is. The connector keeps the last ask in memory, so a connector that restarts sends one more.

**Existing installs must re-grant for `sleep.set`.** The scoped policy holds `rds:ModifyDBCluster` on the clusters named `baori-*` alone. Replace the granted policy with the output of `go run ./cmd/awspolicy`. Until then `sleep.set` is refused and the answer names the right; deploy, wake and the emergency stop go on. The function's own role never holds it.

## The rights the customer grants

`driver.Needed()` in `runtime/internal/drivers/aws/driver/setup.go` is every AWS action the driver calls, and
`VerifyAccess` simulates exactly that list. A customer's credentials need these rights and no others:

| Service          | Rights                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ---------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| IAM              | `iam:CreateRole`, `iam:TagRole`, `iam:GetRole`, `iam:ListRoleTags`, `iam:PutRolePolicy`, `iam:PassRole`, `iam:SimulatePrincipalPolicy`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ECR              | `ecr:GetAuthorizationToken`, `ecr:BatchGetImage`, `ecr:GetDownloadUrlForLayer`, `ecr:GetRepositoryPolicy`, `ecr:SetRepositoryPolicy`, `ecr:BatchCheckLayerAvailability`, `ecr:InitiateLayerUpload`, `ecr:UploadLayerPart`, `ecr:CompleteLayerUpload`, `ecr:PutImage`                                                                                                                                                                                                                                                                                                                                                                      |
| Lambda           | `lambda:CreateFunction`, `lambda:GetFunction`, `lambda:UpdateFunctionCode`, `lambda:PublishVersion`, `lambda:ListVersionsByFunction`, `lambda:CreateAlias`, `lambda:UpdateAlias`, `lambda:GetAlias`, `lambda:PutFunctionConcurrency`, `lambda:DeleteFunctionConcurrency`, `lambda:GetFunctionConcurrency`, `lambda:PutProvisionedConcurrencyConfig`, `lambda:DeleteProvisionedConcurrencyConfig`, `lambda:UpdateFunctionConfiguration`, `lambda:CreateFunctionUrlConfig`, `lambda:GetFunctionUrlConfig`, `lambda:UpdateFunctionUrlConfig`, `lambda:AddPermission`, `lambda:InvokeFunction`, `lambda:DeleteFunction`, `lambda:TagResource` |
| API Gateway      | `apigateway:GET`, `apigateway:POST`, `apigateway:DELETE`, `apigateway:TagResource`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| S3               | `s3:CreateBucket`, `s3:PutBucketTagging`, `s3:PutLifecycleConfiguration`, `s3:GetLifecycleConfiguration`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| DynamoDB         | `dynamodb:CreateTable`, `dynamodb:DescribeTable`, `dynamodb:UpdateTimeToLive`, `dynamodb:TagResource`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Secrets Manager  | `secretsmanager:CreateSecret`, `secretsmanager:DescribeSecret`, `secretsmanager:TagResource`, `secretsmanager:RestoreSecret`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              |
| Scheduler        | `scheduler:CreateScheduleGroup`, `scheduler:DeleteScheduleGroup`, `scheduler:CreateSchedule`, `scheduler:UpdateSchedule`, `scheduler:DeleteSchedule`, `scheduler:TagResource`                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| Resource tagging | `tag:GetResources`                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |

Some rights are checked by AWS on the driver's behalf rather than called by name:

- A create that sends tags also needs its service's tag right. That is why the list holds `iam:TagRole` (the two roles
  are created with tags), `apigateway:TagResource` (the WebSocket stage is created with tags; `apigateway:POST` does
  not cover it) and the `TagResource` right of Lambda, DynamoDB, Secrets Manager and the scheduler.
- Lambda checks the caller's ECR pull rights when it creates or updates a function from an image, and with
  `ecr:GetRepositoryPolicy` and `ecr:SetRepositoryPolicy` it adds the statement that lets Lambda itself read the image
  to the repository's policy. Without them AWS answers CreateFunction with "Lambda does not have permission to access
  the ECR image".

`Needed()` lists actions, not resources. Granting it on every resource would let the deployer create any role, give it
any inline policy and pass it, which is a path to an administrator. So grant the IAM role rights only on
`arn:aws:iam::<account>:role/baori-*` and only with the `baori-boundary` permissions boundary named (see Permissions boundary below), limit `iam:PassRole` with the condition `iam:PassedToService` to
`lambda.amazonaws.com` and `scheduler.amazonaws.com`, grant `iam:SimulatePrincipalPolicy` only on the caller's own
role ARN (`VerifyAccess` simulates the caller's own role), grant `ecr:GetAuthorizationToken` alone in its own
statement on `*` (the call names no repository, so AWS cannot scope it), and grant the nine other ECR rights only on
the base image's repository. That policy is generated, not written by hand: `driver.ScopedPolicy` in
`runtime/internal/drivers/aws/driver/policy.go` builds it from `Needed()`, its tests prove every action is granted
exactly once and on its resource, and an IAM or ECR right it cannot place fails the build instead of landing on `*`.
Print it with `cd runtime && go run ./cmd/awspolicy --account <account> --repository <ECR repository ARN> --deployer
<the deploying role's ARN>`.

`VerifyAccess` asks IAM about each right on the resource that policy grants it on. IAM's `SimulatePrincipalPolicy`
evaluates every action on `*` when the request names no `ResourceArns`, and a right granted only on one repository
simulates as denied on `*` ([SimulatePrincipalPolicy, ResourceArns.member.N](https://docs.aws.amazon.com/IAM/latest/APIReference/API_SimulatePrincipalPolicy.html), read 2026-11-28).
So when `BAORI_AWS_BASE_IMAGE` names an ECR repository (`<account>.dkr.ecr.<region>.amazonaws.com/<name>`, with or
without a tag or digest), the nine repository-scoped ECR rights are simulated with `ResourceArns` set to
`arn:aws:ecr:<region>:<account>:repository/<name>`, and `ecr:GetAuthorizationToken` and every other plain right on
`*`. A base image that names no ECR repository leaves every plain right simulated on `*`, as before. A customer who
grants exactly the generated policy passes the check. Name the deploying role outside `baori-*` (the sandbox uses `sandbox-deployer`), so it
can never rewrite its own policy with the role rights it holds.

### Permissions boundary

Every `baori-*` role carries the permissions boundary `arn:aws:iam::<account>:policy/baori-boundary`. The cloud account owner creates that managed policy; the deployer holds no right on it. The scoped policy allows `iam:CreateRole`, `iam:PutRolePolicy`, `iam:AttachRolePolicy` and `iam:PutRolePermissionsBoundary` on `role/baori-*` only with the condition `StringEquals` `iam:PermissionsBoundary` equal to that ARN, and denies `iam:DeleteRolePermissionsBoundary` on `role/baori-*` and `iam:CreatePolicyVersion`, `iam:DeletePolicyVersion`, `iam:SetDefaultPolicyVersion` and `iam:DeletePolicy` on the boundary policy, so the deployer can never edit, detach or widen it. The boundary allows only what the runtime and scheduler roles hold and denies every IAM action outside `role/baori-*`. `driver.BoundaryPolicy` in `runtime/internal/drivers/aws/driver/boundary.go` generates it; print it filled with your account with `cd runtime && go run ./cmd/awspolicy --account <account> --boundary` rather than typing the account into the JSON below by hand:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "Items",
      "Effect": "Allow",
      "Action": [
        "dynamodb:GetItem",
        "dynamodb:PutItem",
        "dynamodb:UpdateItem",
        "dynamodb:DeleteItem"
      ],
      "Resource": ["arn:aws:dynamodb:*:<account>:table/baori-*"]
    },
    {
      "Sid": "Objects",
      "Effect": "Allow",
      "Action": ["s3:GetObject", "s3:PutObject"],
      "Resource": ["arn:aws:s3:::baori-*/*"]
    },
    {
      "Sid": "Secrets",
      "Effect": "Allow",
      "Action": ["secretsmanager:GetSecretValue"],
      "Resource": ["arn:aws:secretsmanager:*:<account>:secret:baori/*"]
    },
    {
      "Sid": "KeyStore",
      "Effect": "Allow",
      "Action": ["secretsmanager:CreateSecret", "secretsmanager:TagResource"],
      "Resource": ["arn:aws:secretsmanager:*:<account>:secret:baori/keys/*"]
    },
    {
      "Sid": "KeyStoreList",
      "Effect": "Allow",
      "Action": ["secretsmanager:ListSecrets"],
      "Resource": ["*"]
    },
    {
      "Sid": "DataAPI",
      "Effect": "Allow",
      "Action": ["rds-data:*"],
      "Resource": ["*"]
    },
    {
      "Sid": "Schedules",
      "Effect": "Allow",
      "Action": [
        "scheduler:CreateSchedule",
        "scheduler:UpdateSchedule",
        "scheduler:DeleteSchedule"
      ],
      "Resource": ["arn:aws:scheduler:*:<account>:schedule/baori-*"]
    },
    {
      "Sid": "PassSchedulerRole",
      "Effect": "Allow",
      "Action": ["iam:PassRole"],
      "Resource": ["arn:aws:iam::<account>:role/baori-scheduler-*"]
    },
    {
      "Sid": "Logs",
      "Effect": "Allow",
      "Action": ["logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"],
      "Resource": [
        "arn:aws:logs:*:<account>:log-group:/aws/lambda/baori-*",
        "arn:aws:logs:*:<account>:log-group:/aws/lambda/baori-*:*"
      ]
    },
    {
      "Sid": "InvokeFunctions",
      "Effect": "Allow",
      "Action": ["lambda:InvokeFunction"],
      "Resource": ["arn:aws:lambda:*:<account>:function:baori-*"]
    },
    {
      "Sid": "EmergencyStopCapacity",
      "Effect": "Allow",
      "Action": ["lambda:PutFunctionConcurrency", "lambda:DeleteFunctionConcurrency"],
      "Resource": ["arn:aws:lambda:*:<account>:function:baori-*"]
    },
    {
      "Sid": "RunDatabaseSecrets",
      "Effect": "Allow",
      "Action": ["secretsmanager:GetSecretValue"],
      "Resource": ["arn:aws:secretsmanager:*:<account>:secret:rds!cluster-*"],
      "Condition": {
        "StringLike": {
          "secretsmanager:ResourceTag/aws:rds:primaryDBClusterArn": [
            "arn:aws:rds:*:<account>:cluster:baori-*"
          ]
        }
      }
    },
    {
      "Sid": "Queues",
      "Effect": "Allow",
      "Action": [
        "sqs:SendMessage",
        "sqs:ReceiveMessage",
        "sqs:DeleteMessage",
        "sqs:ChangeMessageVisibility",
        "sqs:GetQueueAttributes"
      ],
      "Resource": ["arn:aws:sqs:*:<account>:baori-*"]
    },
    {
      "Sid": "NoIAMOutsideBaoriRoles",
      "Effect": "Deny",
      "Action": ["iam:*"],
      "NotResource": "arn:aws:iam::<account>:role/baori-*"
    }
  ]
}
```

#### Upgrading an existing install

An install made before the boundary has `baori-*` roles without it, and its granted scoped policy lets the deployer write those roles without the boundary. Deploy then refuses before it changes anything, with: "the permissions boundary is missing from the deployer's grant, since its role rights on the baori-* roles do not require the baori-boundary policy (arn:aws:iam::<account>:policy/baori-boundary), so the cloud account owner must create that policy and grant the new scoped policy (see docs/drivers/aws.md, section Permissions boundary), then run deploy again". The account owner: 1) creates the managed policy `baori-boundary` from the `go run ./cmd/awspolicy --account <account> --boundary` output; 2) replaces the deployer's policy with the new `go run ./cmd/awspolicy` output; 3) runs deploy again. Deploy attaches the boundary to each existing `baori-*` role with `iam:PutRolePermissionsBoundary` and names each one (`permissions boundary attached role=...`). If it stops halfway, the error names the roles still without the boundary, and running deploy again attaches only those. Roll back by granting the old scoped policy again (and an older deploy command); roles keep the boundary, which only narrows them.

The base image (`BAORI_AWS_BASE_IMAGE`) must be in an ECR repository in the customer's own account, in the region the
customer deploys to. Sharing one base image from a Baori-owned account with many customer accounts is not supported yet
([TD-01M86KPMBNW6K0SY0ANKCMPVJ5](../instructions/tech-debt/TD-01M86KPMBNW6K0SY0ANKCMPVJ5.md)).

A new function runs as its environment's own role (`environmentPolicy`), whose rights name that environment's resources
alone, [its key folder](#the-folder-of-the-servers-keys) included. A function from before that role runs as the shared
runtime role (`runtimePolicy`), which holds what such a function calls: item reads and writes on the
`baori-*` tables, object reads and writes in the `baori-*` buckets, reading the secrets under `baori/`, creating and
tagging the keys under `baori/keys/`, listing the names of secrets, the Data API,
the schedules named `baori-*`, passing the scheduler role, and `logs:CreateLogGroup`, `logs:CreateLogStream` and
`logs:PutLogEvents` only on the log groups `/aws/lambda/baori-*` and their streams. Neither role holds an ECR right: Lambda pulls
the image with the deployer's rights, not the function's.

The sandbox tests need rights beyond `Needed()`: `TestSandboxConcurrency` reads the account's concurrency limit with
`lambda:GetAccountSettings`, `TestSandboxStreamingCeiling` opens the function address with `lambda:InvokeFunctionUrl`
on the `baori-*` functions, and `TestSandboxAuroraResume` uses the Data API on the sandbox cluster with its secret.
The front desk suite also needs `dynamodb:PutItem`, `GetItem`, `UpdateItem` and `DeleteTable` on its own
`baori-sandbox-desk-*` tables, which the harness-only policy grants on those tables only.
The sandbox role `sandbox-deployer` holds them in a separate harness-only policy, so its `baori-needed` policy stays
exactly the `ScopedPolicy` output. `node scripts/aws-sandbox.mjs setup|teardown|sweep|env` sets the sandbox up and
tears it down; every subcommand prints its plan with `--dry-run` and refuses to change anything without `--yes`.
Setup and teardown make and delete IAM identities, the cluster, the repository and the budget, so they run with
administrator credentials in the sandbox account; the tests and the sweep run as the two sandbox roles. Since
`Remove` keeps data, a separate `sandbox-sweeper` role deletes the tables, buckets and `baori/` secrets of finished
sandbox environments and gives the `/aws/lambda/baori-*` log groups a short retention; the deployer holds no delete
right. The manual-only workflow `.github/workflows/aws-sandbox-nightly.yml` runs the tests as the deployer and then the
sweep as the sweeper. The 30 USD budget only alerts; the cluster's minimum capacity 0 and auto-pause are what hold the
cost down. On a new account the `baori:sandbox` cost allocation tag cannot be activated until AWS has seen it, up to
24 hours; setup warns and carries on, and until the tag is active the budget's filter matches nothing. Run sweep before teardown, since teardown deletes the sweeper role.

Real AWS found all of this. On 24 November 2026 the sandbox run in eu-west-3, as `baori-deployer` holding exactly the
old `Needed()`, was refused one step at a time: IAM refused CreateRole without `iam:TagRole`; S3 refused every bucket
write with `HeadersNotSigned content-md5`, because `sigv4.SignHTTP` sent Content-MD5 without signing it (it now signs
content-md5 beside host, content-type and the x-amz headers, and still signs no header the transport may rewrite);
DynamoDB refused the table's time to live with `ResourceNotFoundException` while the table was still being created (the
front desk now waits until the table has left CREATING); Lambda refused CreateFunction without the repository policy
rights; API Gateway refused the tagged stage without `apigateway:TagResource`; and EventBridge Scheduler refused every
schedule create and delete with "ClientToken cannot be empty." (the wakes client now sends a fresh client token with
each call and reuses it only for that call's retries, so arming a wake again after a cancel is applied, not replayed).
The emulator checks none of these, so `TestAC1NeededHoldsEveryRightTheDriverCallsAndNoOther`,
`TestAC3ContentMD5IsSignedWhenItIsSentAndOnlyThen`, `TestAC4EveryBucketWriteSignsItsContentMD5`,
`TestATableStillBeingCreatedIsWaitedForBeforeItsTimeToLive` and `TestAC5EveryScheduleCallCarriesItsOwnClientToken`
hold them instead, and the S3 and scheduler test fakes refuse an unsigned Content-MD5 and a missing client token as
real AWS does. A right added to `baori-deployer` reached API Gateway only after about 6 to 9 minutes, although IAM's
policy simulation allowed it at once, so wait that long before re-running after changing the role.

## The location gate on AWS (change 01M985KK65DZ04KQKHY6E2M1X5, 7 December 2026)

With `BAORI_LOCATION_DRIVER=aws`, the location gate (see [the server driver](server.md)) creates a location and attaches its environments. `AttachEnvironment` runs these steps in order: the environment role, the store (bucket, front desk and memory key), the run database, the queues, the log group, the function, the doors and the schedule group.

- **One role per environment.** A new function runs as its environment's role, and every resource the role names belongs to that environment only. An existing function keeps its role. The self-invoke policy is still written on the location runtime role for older functions.
- **The run database.** One Aurora PostgreSQL 16.3 Serverless v2 cluster per environment, with a writer and the Data API on. It pauses itself when idle; the guard retries a resuming database for up to 60 seconds. Attach reads the cluster back. The function gets three settings: `BAORI_RUN_DATABASE_ARN`, `BAORI_RUN_DATABASE_SECRET_ARN` and `BAORI_RUN_DATABASE_NAME`. The guard falls back to them when its own Data API settings are empty.
- **The queues.** Each environment gets `<environment id>-queue` and its dead-letter queue `<environment id>-dead`.
- **Log retention.** Each log group is made with its retention: the `baori.log-retention-days` tag, or 7 days in staging and 30 in production when the tag is absent. `baori.production` marks production.
- **The memory key never leaves the gate.** It is made inside the gate and never returned. A key that already exists, even one scheduled for deletion, is kept and never sent again.
- **Guarded delete (F7).** The memory key cannot be deleted while the run database exists.
- **New rights.** `Needed()` adds `rds:CreateDBCluster`, `rds:CreateDBInstance`, `rds:DescribeDBClusters` and `rds:AddTagsToResource`; `sqs:CreateQueue`, `sqs:GetQueueUrl`, `sqs:SetQueueAttributes` and `sqs:TagQueue`; and `logs:CreateLogGroup`, `logs:PutRetentionPolicy` and `logs:TagResource`; and `secretsmanager:DeleteSecret`. The permissions boundary adds two statements: `Queues` (send, receive, delete, change visibility and read attributes on `baori-*` queues) and `RunDatabaseSecrets` (`secretsmanager:GetSecretValue` on `rds!cluster-*` secrets, only where the `aws:rds:primaryDBClusterArn` tag names a `baori-*` cluster). RDS may need `iam:CreateServiceLinkedRole` the first time in an account; it is not in `Needed()`.

## The customer's own role for the location gate (change 01M9BD4ZR4N0XEXZV89D5YHNS5, 8 December 2026)

With `BAORI_LOCATION_DRIVER=aws`, the gate never works in your account with its own credentials. For every call (create a location, attach an environment, deploy to an environment) it assumes a role you create, with the external id you set, and builds the AWS driver from the temporary credentials of that one call. Nothing is cached: each call asks STS again, at the regional STS endpoint of the location's region, for the shortest session AWS allows (900 seconds), with the session name `baori-<location>`.

- No role set: every gate call is refused with `location-role-missing`, naming `BAORI_LOCATION_ROLE_ARN`. The gate never falls back to the connector's own credentials.
- Role cannot be assumed (wrong ARN, wrong external id, trust policy or account mismatch): the call is refused at once with `location-role-refused` after one STS request. There is no retry and nothing is latched; a refused deploy is listed in the report's `refused_releases`, and the next call (Egret's next sync) assumes the role again.

You create the role by hand, once per account; a setup template is not shipped yet. Checked against the AWS IAM User Guide (external id for third parties, MFA in policies) and the STS `AssumeRole` reference on 8 December 2026.

### Step 1: choose the external id

Pick a value unique to you, for example a random string of 32 letters and digits. AWS treats the external id as an identifier, not a secret, but Baori keeps it as one: set it with `BAORI_LOCATION_EXTERNAL_ID` or `BAORI_LOCATION_EXTERNAL_ID_FILE`. The STS reference allows 2 to 1224 characters of letters, digits and `+=,.@:/-`, with no spaces. It is what closes the confused-deputy hole: the gate sends it on every `AssumeRole` call, and a call without it, or with another customer's, is refused by your trust policy.

### Step 2: create the role with this trust policy

In IAM, create a role named, for example, `baori-gate-access` (outside `baori-*`, so the gate's own role rights can never rewrite it). `<gate principal>` is the ARN of the role or user the connector's own credentials belong to, the only principal allowed to ask for your role:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "BaoriGateAssumesWithTheExternalId",
      "Effect": "Allow",
      "Principal": { "AWS": "<gate principal>" },
      "Action": "sts:AssumeRole",
      "Condition": {
        "StringEquals": { "sts:ExternalId": "<your external id>" }
      }
    }
  ]
}
```

Leave the role's maximum session duration at its default of one hour; the gate asks for 900 seconds.

### Step 3: grant the role the gate's rights and nothing more

Attach the scoped policy the driver needs and the permissions boundary, as in [The rights the customer grants](#the-rights-the-customer-grants): create `baori-boundary` from `cd runtime && go run ./cmd/awspolicy --account <account> --boundary`, then attach the output of `go run ./cmd/awspolicy --account <account> --repository <repository ARN> --deployer <this role's ARN>` to this role as its only permission policy. It holds the create, attach and deploy rights on `baori-*` resources only; grant nothing else, and never `*` on `*`.

### Step 4: who may call the gate: invoke only, with MFA (AF-D133)

On managed AWS a person reaches the gate from their laptop through your own role, which may only invoke the gate and only with MFA. Give the people who release a role whose trust policy requires MFA:

```json
"Condition": { "Bool": { "aws:MultiFactorAuthPresent": "true" } }
```

and whose only permission is to invoke the gate, for example `lambda:InvokeFunctionUrl` (or `lambda:InvokeFunction`) on the gate function's ARN. `aws:MultiFactorAuthPresent` is only present on short-term credentials, so long-term access keys never match it. That role holds no right in the `baori-*` resources: what the gate does is decided by the signed request and the trust policy, not by the caller's AWS rights.

### Step 5: give the gate the two settings

Set both, together, on the connector (each also as `_FILE`): `BAORI_LOCATION_ROLE_ARN=arn:aws:iam::<account>:role/baori-gate-access` and `BAORI_LOCATION_EXTERNAL_ID=<your external id>`. One without the other stops the connector at start, naming the missing key. To check the role before the first call, run `aws sts assume-role --role-arn <role ARN> --role-session-name baori-check --external-id <your external id> --duration-seconds 900` with the gate principal's credentials; it must answer credentials, and the same command without `--external-id` must be refused.

## The layer 2 emulator

Floci (MIT, free) answers every service the driver calls; MiniStack and LocalStack's paid plan were not needed
(D-01M7YV94VJ81BS0JTBNG7HCRGZ). `docker/compose.aws.yaml` brings it up beside a local registry, merged with `-f`. The
proofs behind the `dockerproofs` tag are acceptance 13 (a signed deploy behind the front door with the customer's own
credentials, an unsigned image refused), the B9a wakes firing with the runtime process stopped, the front desk
conformance suite, the shared driver suite and a part-way attach that `Remove` cleans up. The emulator showed the scheduler fills only the literal
`<aws.scheduler.scheduled-time>` attribute, so the wakes driver now writes it unescaped.

## Open items: real-AWS numbers

A1, A2, A3 and the `at()` half of A7 are measured. Each item has a sandbox test in
`runtime/internal/drivers/aws/sandbox/`, built only under the `awssandbox` tag, which only a configured sandbox account
runs; without `BAORI_AWS_SANDBOX_ACCOUNT` and `BAORI_AWS_SANDBOX_REGION` the test fails naming them, and a test that
deploys also needs `BAORI_AWS_BASE_IMAGE`. A4 and A8 are ready to measure (see "Measuring A4" and the A8 paragraph below), and no
open item is left under `awssandboxopen`. The sandbox tests never run locally, in the Docker proofs or in CI.

| Item | Real-AWS number                                                                                                                                                                                 | Sandbox test                   |
| ---- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------ |
| A1   | Cold start of the runtime image as a Lambda container: 12.6 s for a new version's first call, 1.03, 1.06 and 5.2 s for later runs; 65 to 85 ms warm                                             | `TestSandboxColdStart`         |
| A2   | Aurora Serverless v2 resume time on the first Data API statement: 15.9, 18.7, 19.8, 32.7 and 18.8 s in five runs; budget 60 s by default, set by `resumeBudgetSeconds`                          | `TestSandboxAuroraResume`      |
| A3   | Account concurrency limit: 400, all unreserved; provisioned copies under load still owed                                                                                                        | `TestSandboxConcurrency`       |
| A4   | API Gateway WebSocket limits: largest frame 32,644 bytes kept, 32,899 refused (1009); idle close after 600 s and kept-alive close after 7200 s (1001); one run, 25 November 2026                | `TestSandboxWebSocketLimits`   |
| A5   | S3 lifecycle timing: how long after the rule's day an object moves; owed, the probe object went with the teardown                                                                               | `TestSandboxLifecycleTiming`   |
| A6   | DynamoDB TTL lag: how long after expiry the sweep removes an item; owed, a run waits up to 49 hours                                                                                             | `TestSandboxDynamoTTLLag`      |
| A7   | EventBridge Scheduler lateness: 21, 26, 43 and 5 s for four `at()` schedules; a wake reaches the guard but does no work on the stock image (TD-01M88GCXZ9Q57DQG6J1SAF66VR); `cron()` still owed | `TestSandboxSchedulerLateness` |
| A8   | Response streaming through the function address up to the 15 minute ceiling: ready to measure, owed (see below)                                                                                 | `TestSandboxStreamingCeiling`  |

A1, A3, A5 and A7 were run on 24 November 2026 in eu-west-3 as `baori-deployer`, holding exactly `Needed()` plus its
harness-only policy, each once, after the fixes in "The rights the customer grants" above:

- A1, `TestSandboxColdStart`: the first call of a freshly published version took 12.6 s, and the next call 77 ms. A
  later cold start of the same image, in the A7 run, logged an init of 260 ms, so most of the 12.6 s is Lambda
  preparing a new image version on its first call, not the runtime starting.
- A3, `TestSandboxConcurrency`: the account's concurrency limit reads 400, all of it unreserved. Asking for one
  provisioned copy on the live alias was answered in 243 ms; that is the request, not the copy being ready, and how
  provisioned copies behave under load is still owed.
- A5, `TestSandboxLifecycleTiming`: the bucket, its tags and its one-day expiry rule on `timing/` were written as the
  deployer, which the unsigned Content-MD5 had blocked. The test writes no object, so on 24 November 2026 at 11:19 UTC
  the object `timing/a5-probe.txt` was put in `baori-sandbox-lifecycle-<account>` by hand; S3 states it may expire from
  26 November 2026 00:00 UTC. The sandbox teardown on 24 November 2026 deleted it before then, so the A5 number is
  still owed and needs a fresh sandbox account.

All five measurable tests were then run again the same day, as `baori-deployer` holding exactly the 53 actions of
`Needed()`, and all passed with no refused call in CloudTrail: A1 1.06 s cold and 85 ms warm on a version Lambda had
already prepared, A2 19.8 s, A3 400 unreserved, A5 the rule written, A7 26 s late. The account was torn down
afterwards. [The sandbox run record](aws-sandbox-run-2026-11.md) gives the setup, every run, the bugs each found and
the pull request that fixed it, and the teardown.

- A7, `TestSandboxSchedulerLateness`: a one-time wake armed for `at(2026-11-24T11:16:06)` reached the function at
  11:16:27.6 UTC (Lambda's START line, after an init of 260 ms), about 21 s late. One sample; the lateness of a
  `cron()` schedule is still owed. The test keeps the environment three minutes past the wake and names the log group
  to read the delivery from, since nothing else invokes the function.

A6 is measured by `TestSandboxDynamoTTLLag`: it writes three items that expire a minute later, polls every minute
until the table's sweep removes each one, and prints each item's lag in seconds after its expiry and the largest. It
passes only when every item is removed within the 48 hours AWS states for its sweep and the desk never returned an item
at or after its expiry. Run it with `go test -tags awssandbox -timeout 49h`. The lag decides nothing: correctness
stays on the item's own expiry, which the desk checks on every read. Measured on AWS: not yet, no sandbox account has
run it (TD-01M80CEXNXVWV4EV8KP4B9Z06P, D-01M80CBH4J09MYD2MRJ2XPSC8W); the number goes in this row and in O3 of
`docs/design/remaining-build.md`. A dry run on the Floci emulator passed with a largest lag of 60 seconds, one poll, which is the emulator's
sweep, not AWS's.

A2 is measured by `TestSandboxAuroraResume`: it opens the Data API store on a paused cluster and logs how long the
first statement took to resume and answer. Measured on AWS on 24 November 2026 in eu-west-3, one run: 18.7 seconds
from a paused cluster (cluster `baori-sandbox`, instance `baori-sandbox-1`, minimum capacity 0, auto-pause after 300
seconds) to the store opened and answering, with the store retrying `DatabaseResumingException` read from the header.
That was inside the 35 second budget of the time; a later 32.7 second resume led the owner to raise the default to 60 seconds and make it configurable. The first run, on 23 November 2026, found the header bug
above instead of a number. To measure again, wait until CloudWatch `ServerlessDatabaseCapacity` for the instance
`baori-sandbox-1` reads 0, then run `go test -tags awssandbox -run TestSandboxAuroraResume ./internal/drivers/aws/sandbox/`
from `runtime/` with `BAORI_AWS_SANDBOX_CLUSTER_ARN` and `BAORI_AWS_SANDBOX_SECRET_ARN` set. A resume longer than 35
seconds would set the budget to the measured time plus a margin in a later change.

A8 is measured by `TestSandboxStreamingCeiling` (`sandbox/streaming_test.go`, `awssandbox` alone). It deploys as the
other sandbox tests do, caps the function at one copy so the run and its stream meet in the same guard, starts a run of
a waiting agent through the signed function address and follows that run's event stream for as long as Lambda allows.
It logs the time to the first byte, each piece with its offset, the bytes, the elapsed time and how the stream ended:
cleanly, cut mid-chunk, or with an error. The stock image holds no plans and no keys, and the guard answers an unknown
run with 404 and a caller of the address with no key with 401, so the image the sandbox deploys must be built with a
plan whose run waits (for an approval, say) and a keys file. Set `BAORI_AWS_SANDBOX_STREAM_KEY` to a key in that file,
`BAORI_AWS_SANDBOX_STREAM_AGENT` to the waiting agent and, when it needs one, `BAORI_AWS_SANDBOX_STREAM_INPUT` to its
input as JSON, and run it with `go test -tags awssandbox -timeout 30m -run TestSandboxStreamingCeiling`. Measured on
AWS: not yet, no sandbox account has run it since the bootstrap could stream.

### Measures over many samples

These measures are in `runtime/internal/drivers/aws/sandbox/measure_test.go`, under the `awssandbox` tag. With no
sandbox account each one says by its name that it is off and measures nothing; with an account every other setting is
required. No number from them is known, so none is given here. How they are counted is tested without AWS: a
percentile is the nearest rank, so it is always a time that was measured, and a schedule's lateness takes the first
start after each due time, not a delivery tried again.

| Measure                                                                                                                   | Sandbox test                        | State              |
| ------------------------------------------------------------------------------------------------------------------------- | ----------------------------------- | ------------------ |
| The largest statement parameter the Data API takes and the largest answer it gives                                        | `TestSandboxDataAPILimits`          | Built, not run yet |
| How often the store of one run calls the Data API, and in how many billed parts, to be priced with the account's own bill | `TestSandboxDataAPICallsPerRun`     | Built, not run yet |
| Cold and warm start as p50 and p95 over many samples                                                                      | `TestSandboxColdAndWarmPercentiles` | Built, not run yet |
| Provisioned copies: how long until they are ready, and calls at once within and past their number                         | `TestSandboxWarmCopiesUnderLoad`    | Built, not run yet |
| How long after its due time an object goes, which needs a run on each of several days                                     | `TestSandboxObjectExpiry`           | Built, not run yet |
| How late a repeating schedule starts the function, as p50 and p95                                                         | `TestSandboxCronLateness`           | Built, not run yet |

`.github/workflows/aws-sandbox-nightly.yml` runs them in a step of their own when a person starts it. They need the rights
the harness-only policy gained for them: reading the starts from the function's logs, reading the state of the
provisioned copies, and the objects of the lifecycle bucket. The customer's policy did not change.

### Measuring A4

A4 is measured by `TestSandboxWebSocketLimits`, under the `awssandbox` tag alone. It deploys an environment with the
same helper as A1, A3 and A7, finds the environment's WebSocket API (`<environment id>-socket`, stage `live`) and runs
three probes at once over `runtime/internal/stream/wsclient`, the standard-library WebSocket client the Pusher proof
also uses:

- the idle time: one connection that sends nothing, watched until API Gateway closes it or 15 minutes pass;
- the connection time: one connection that sends `{"action":"keepalive"}` every 5 minutes (`broadcast.Heartbeat`),
  watched until API Gateway closes it or 2 hours 10 minutes pass;
- the largest frame: on a fresh connection per probe, a binary search from 1 KiB to 256 KiB, to within 256 bytes, for
  the largest single text frame after which the stage still answers a ping.

It logs one `A4 real-AWS` line per number, with the close code; a watch still open at its ceiling is logged as a lower
bound. Run it from `runtime/` with `go test -tags awssandbox -timeout 3h -run TestSandboxWebSocketLimits
./internal/drivers/aws/sandbox/`. Run on AWS on 24 November 2026: API Gateway answered the
first dial with 502, as TD-01M86VNJ400XH15GRSK9YDB4FV predicted, so none of the three numbers is measured yet.

What is proven without AWS: the client (TLS, ping, pong, close codes, 7, 16 and 64 bit frame lengths) against fake
servers, and the probes on fake time against a fake stage with the documented limits (10 minute idle close, 2 hour
close, 32 KiB frame), in the normal Go test run. The `dockerproofs` test
`TestA4ProbesRunAgainstADeployedEnvironmentsWebSocketAPI` deploys an environment on Floci and runs the probes through
the emulator's `/ws/<api>/<stage>` address: the connection is accepted, the idle and kept-alive connections were still
open at 3 and 4 seconds and every frame up to 256 KiB was taken: Floci enforced no limit within those bounds. Only
real AWS can show the three numbers. The first real run failed at its first dial with 502, since the runtime image
answered `$connect` with a body that had no `statusCode`; the bootstrap now answers each route event, so the next run
can measure them.
