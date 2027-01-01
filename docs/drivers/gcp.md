# The Google Cloud driver

The Google Cloud driver is an implementation of the B28 driver contract (`runtime/internal/drivers`). It runs a
Baori runtime in the customer's own Google Cloud project: the runtime image as a Cloud Run service from Artifact
Registry, long runs and wakes as Cloud Run jobs, the run database on Cloud SQL for PostgreSQL over the built-in unix
socket, and one Cloud Scheduler job that ticks the held wakes each minute. It lives in `runtime/internal/drivers/gcp`
and passes the shared driver suite in `runtime/internal/drivers/drivertest` unchanged, on `httptest` fakes of the shapes
the pages under Sources document (change 01M8HT3D7RWRDKE506V8H6E9JV, workstream W8).

Every call is plain HTTPS through the one REST client in `runtime/internal/drivers/rest` (retry on 429 and 5xx only,
long-running operation polling, the token cache, an answer size cap, a test run that refuses any host that is not
local). There is no Google client library. One endpoint seam, `BAORI_DRIVERS_GCP_ENDPOINT`, is empty in production,
which means each API's own host, and set means that address for every API; a test run refuses it unless it is
`localhost` or a loopback address. Cloud words stay inside `runtime/internal/drivers/gcp`; nothing in Baori's core
assumes Google Cloud.

B28 asks every driver to answer the capability questions in its own page before it is built. These are the Google Cloud
driver's answers. Every figure about real Google Cloud is dated and sourced under Sources; every number the real
service must still prove is an open item at the end, and no fake's number is reported as a real-Google result.

## Capability questions

### Database reach without standing network cost

The run database is Cloud SQL for PostgreSQL, the smallest shared-core machine (`db-f1-micro`, Enterprise edition, one
zone, 10 GiB of SSD). Cloud Run reaches it over the built-in unix socket at `/cloudsql/<project>:<region>:<instance>`:
the service attaches the instance as a `cloudSqlInstance` volume and mounts it at `/cloudsql`, and the service account
holds `roles/cloudsql.client`. The instance has a public IPv4 address and no authorised network, so nothing but the
socket and the Cloud SQL connector reaches it. There is no VPC connector, no NAT and no other network resource that
costs money while idle. The runtime logs in with IAM database authentication (the `cloudsql.iam_authentication` flag),
as the service account's own database user, so there is no database password to store anywhere. The runtime finds the
socket in the settings `BAORI_GCP_SQL_CONNECTION` and `BAORI_GCP_SQL_USER`, which the first attach sets with
`BAORI_TARGET=gcp`. The guard connects over `host=/cloudsql/<connection>` as that user, and before each new connection
pgx's before-connect hook asks the metadata server
(`http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/token`, header
`Metadata-Flavor: Google`) for the account's short-lived OAuth token and signs in with it as the password
(`runtime/internal/store/postgres/cloudsql`). The token is kept until a minute before it expires and never logged. The
metadata server is reached only on that path, by its own client with no proxy, never through the outbound fence that
governs runs; a `GCE_METADATA_HOST` override is taken only for a loopback host. When `BAORI_DATABASE_URL` is set it wins,
as on the other clouds. Sources: https://cloud.google.com/sql/docs/postgres/iam-logins and
https://cloud.google.com/compute/docs/metadata/querying-metadata, read 28 November 2026.

### Database pause and wake time

Cloud SQL has no automatic pause. `Sleep` lets every warm Cloud Run copy go and sets the instance's
`settings.activationPolicy` to `NEVER`, which stops it; `Wake` sets it to `ALWAYS`, starts it, waits for the Cloud SQL
operation to finish, opens the service again and resumes the tick job. Neither is ever automatic: no other method
touches the activation policy (`TestAC49SleepAndWakeSetTheDatabaseNeverAndAlwaysAndNothingElseDoesItAutomatically`).
While stopped, the disk and its data stay and are still billed, and every run that needs the database fails until
`Wake`. How long a start takes on a real instance is open item G2. AlloyDB scale-to-zero is a Preview feature, so it is
not used.

### Front desk store

The front desk is the desk table in the Postgres run database (the same table the server driver uses when its store is
durable), so there is no Firestore and no second database. Expiry is checked on read against the guard's clock, so it
needs no time-to-live sweep.

### Invocation ceiling and streaming

A Cloud Run request lasts at most 60 minutes (the default is 5 minutes), and the driver sets `template.timeout` to
`3600s`. Callers who wait follow B25 and OQ-O (c): a request answers within 25 seconds (`jobrun.AnswerWithin`), and a
longer run goes on in a Cloud Run job execution, whose own timeout is the invocation end that split rule 3 reads
(`jobrun.Execution.End`); the job's timeout reaches the guard as `--time-left`. When Cloud Run sends SIGTERM before it
ends an instance, the shared `jobrun` package (`Execution.Drive` and `Continue`, the same one the Azure driver uses)
saves the run and arms exactly one continue wake
(`TestAC49AStopSignalMidStepOnTheRunJobSavesTheRunAndArmsOneContinueWakeThroughTheSharedJobrunPackage`), and the guard
wake in the job runs inside it (`runtime/cmd/guard/wakecmd.go`). The service and both jobs set their container command
to `/var/task/bootstrap`, since the image's entrypoint is the Lambda base script, which ignores arguments; the due job's
arguments are `wake --due --time-left 5m0s` and a run job execution's `wake --wake <wake JSON> --time-left 1h0m0s`, the
same form as Azure's. Cloud Run
supports streamed HTTP responses with no configuration, so a server-sent stream works up to the same request timeout.
Outside a request, a service on the default request-based billing has its CPU throttled, which is why long work is a job
and not a background thread.

### WebSockets

Cloud Run serves WebSockets as long-running HTTP requests, subject to the request timeout (up to 60 minutes), after
which the client must reconnect; Google advises session affinity so a client returns to the same instance. There is no
WebSocket gateway as API Gateway is on AWS: a connection ends at the Cloud Run service itself and holds an instance
while it is open. The runtime's heartbeat and reconnect work is the runtime's, not the driver's. This is a gap against
AWS, recorded as open item G5.

### One-time and repeating wakes

Wakes are held wakes, chief ruling OQ-N: each is a row in the run database, and `Schedule` and `Unschedule` go to the
held-wakes scheduler (`runtime/internal/wakes/held`) the driver is given (`Config.Held`), so a wake is unique by its
name. The driver makes one Cloud Scheduler job per environment, `<environment>-tick`, with the cron `* * * * *` in UTC.
Each minute it posts to `https://run.googleapis.com/v2/projects/<project>/locations/<region>/jobs/<environment>-due:run`,
which starts the Cloud Run job that runs `guard wake --due`; that job fires the wakes that are due. A wake therefore
fires at most about a minute late, plus the job's start. There is no Cloud Tasks queue, so Cloud Tasks' 30 day limit on
a task's schedule time never applies. With no held-wakes scheduler given, `Schedule` and `Unschedule` return
`drivers.ErrNotSupported` naming the missing piece.

One departure from the first research note: the Scheduler job signs its request with an OAuth token for the service
account (`httpTarget.oauthToken`, scope `cloud-platform`), not an OIDC token. The Cloud Scheduler page says an OAuth
token is for Google APIs on `*.googleapis.com` and an OIDC token is for Cloud Run services and other endpoints, and the
Cloud Run page for running a job on a schedule uses an OAuth token for the same `:run` address.

### Queue

The Google Cloud driver has no queue in this change, as on AWS: Cloud Tasks and Pub/Sub are out of scope, and every
wake goes through the held wakes and the one tick. A queue is a later item.

### Secret store

Secret Manager can hold secrets (`versions/latest:access`), and the driver does not use it in this change. No secret
passes through the driver: the database login is IAM, the settings an environment carries hold no key or policy
material, and the service-account key is read from the customer's environment, held in memory and never written.
**Debt:** the runtime's memory key (`BAORI_MEMORY_KEY`) is not created by this driver. AWS stores it in Secrets Manager;
a Secret Manager version mounted as a Cloud Run secret environment variable is the matching step, and it is recorded as
open item G7.

### Object store lifecycle

There is no object storage on Google Cloud in this change (chief ruling OQ-S), so there is no bucket to give lifecycle
rules, and nothing to delete. Cloud Storage `lifecycle.rule` through `buckets.patch` is available when a later item
needs a bucket. `Inventory` finds what the driver made by labels from each API's own list, filtered on this side: Cloud
Run services and jobs, Cloud SQL instances, the Artifact Registry repository and the Cloud Scheduler job. Cloud Scheduler
jobs have no labels, so their labels are kept as JSON in the job's `description`, which holds up to 500 characters; tags
too long for it are refused by name (`ErrTags`). Cloud Asset search is not used, since it needs its API enabled and is
only eventually consistent.

### Account concurrency limits and reserved capacity

`ApplyScaling` sets the template's `scaling.maxInstanceCount` from the lanes (a new service starts at 10) and
`scaling.minInstanceCount` from `Reserved`, so reserved copies stay warm and are billed as idle minimum instances; zero
reserved lets every copy sleep. Memory goes to the container's `resources.limits.memory`. Concurrency per instance is
80, Cloud Run's default. `SleepAfter` is Cloud Run's own idle timeout and is not set. Project quotas on Cloud Run
instances and on Cloud SQL connections are shared by everything in the project; the real limits are open item G3.

## How the methods behave

| Method                    | On Google Cloud                                                                                           |
| ------------------------- | --------------------------------------------------------------------------------------------------------- |
| `verifyAccess`            | Signs in, then `projects:testIamPermissions` with the exact list; names each permission not granted       |
| `createLocation`          | Creates the Artifact Registry Docker repository `baori` in the region, labelled with the location's tags  |
| `attachEnvironment`       | Makes the Cloud SQL instance and its IAM user, the Cloud Run service, the due and run jobs and the tick   |
| `deploy`                  | Checks the signature first; patches the service to the image by digest with the etag; polls the operation |
| `applyScaling`            | Sets the copies cap, the warm copies and the memory on the template                                       |
| `wake` / `sleep`          | `activationPolicy` `ALWAYS` or `NEVER` on Cloud SQL; wake also reopens the door and resumes the tick      |
| `schedule` / `unschedule` | The held wakes in the run database; one repeating Cloud Scheduler job ticks them                          |
| `pause` / `stop`          | `drivers.ErrNotSupported`: the B7 controls are the console's, applied in the run database                 |
| `emergencyStop`           | Closes the service to all traffic (`INGRESS_TRAFFIC_NONE`) and pauses the tick; `wake` opens them again   |
| `health` / `metrics`      | Reads the service; metrics sum `request_count` over the last hour from Cloud Monitoring                   |
| `estimateCost`            | A dated static price table, always labelled an estimate; no billing API key                               |
| `inventory`               | Everything this driver made, by labels                                                                    |
| `remove`                  | Stops the service's traffic and the tick; **never deletes data**: Cloud SQL and the registry are kept     |

The driver never sends a `DELETE`: that is how `Remove`, a deploy and a rollback delete nothing
(`TestAC50RemoveStopsTheServiceAndTheTickDeletesNothingAndKeepsTheDatabaseAndImagesListed`). Anything Google Cloud
cannot do is answered `drivers.ErrNotSupported` in the table above: `pause` and `stop` of one agent or run, and
`schedule` and `unschedule` while no held-wakes scheduler is given.

## After an upgrade

An environment deployed before environments had an owner is refused as `deploy-environment-unclaimed` on its next deploy,
and nothing is changed. If it is yours, run the same `baori deploy` command once with `--claim-environment`, and without
`--application`. Its id, runs and secrets stay. See [whose environment it is](aws.md#whose-environment-it-is).

## Live mode

A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment: no model and no vendor is
called, and nothing real is sent or changed. No deploy sets it, and `baori deploy` has no flag for it. The guard's start
line says which mode it serves in (`mode=fakes` or `mode=live`), so read it in the log before you trust an answer.

Set it as an environment variable of the Cloud Run service, then deploy once more. The service makes a new revision with
it, which is live when the traffic goes to the latest revision, as it does after a deploy. After a rollback the traffic
stays on the chosen revision until the next deploy. The due and run jobs copy the variables of the service at each
deploy, so until that deploy a run a schedule starts is still on fakes. A later deploy keeps the variable.

This driver makes no memory key, and a live guard on Postgres does not start without one: set `BAORI_MEMORY_KEY` on the
service as well (see Secret store).

## Deploy, pinned versions and rollback

Only the plan is pinned. A waiting run keeps the plan it started with, but its next step runs on the code of the release that is live then. Continuing on the version a run started on works on AWS alone ([TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y](../instructions/tech-debt/TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y.md)).

A deploy checks the image first with `runtime/internal/imagesig` (the same check every deploy path runs): an image named
by tag only, an unsigned image, one signed with another key, or a payload naming another digest is refused before any
call to Google. Then it reads the Cloud Run service, sets the container image to `<repository>@sha256:<digest>`, sets the
traffic to the latest revision, and patches with the service's `etag` in the body, so a deploy changes only the version
it read. A patch that loses to another writer (409 or 412) is read and tried again, three times, then refused with
`ErrConflict`. The patch returns a long-running operation, which the driver polls (`rest.GoogleOperation`) until it is
done; an operation that ends with an error is refused naming its code and never its message. The due and run jobs are
then moved to the same image.

Cloud Run keeps every earlier revision, and the driver never deletes one. `Deploy` lists as kept the earlier digests that
runs still pin. `Rollback` sends all traffic to the newest earlier revision a run still pins (`TRAFFIC_TARGET_ALLOCATION_TYPE_REVISION`
at 100 percent) and `RollbackTo` does the same for the revision a verified release record names; with nothing kept, they
refuse with `ErrNothingKept` or `ErrNotHeld` and the sentence that tells the way back. The next deploy sets the traffic
to the latest revision again.

### Deploy flags (change 01M8HT3D7RWRDKE506V8H6E9JV)

`baori deploy --target gcp --environment <name> --region <region> --credentials env|env:<PREFIX> --sign-key <key>`. `--account <project id>` is needed. Under the prefix: `GOOGLE_SERVICE_ACCOUNT_KEY`, the whole key JSON. `BAORI_GCP_BASE_IMAGE` is `<region>-docker.pkg.dev/<project>/baori/<repo>`. A missing key stops the deploy with `deploy-access-missing`, naming exactly `<PREFIX>KEY`, before any cloud change. The push runs `CreateLocation` first so the registry exists, and the registry login stays in memory. `baori rollback --target gcp [--digest <digest>]`, with the same cloud flags and `--sign-key` (rollback is its own command by AF-D122 and AF-D164, so `baori deploy` has no `--rollback`), redeploys a kept release from `.baori/releases/gcp-<environment>.json` with no build, push or sign: Go checks the record again, calls `RollbackTo`, and when the driver cannot, deploys the kept image by digest. The connector is not installed on this target (TD-01M8J661819DD3001M9W4FFP6H), and the base image an attach starts runs unsigned until the first deploy (TD-01M8J66C328V11G6D349Q4YVSQ).

## Setting up Google Cloud with `baori deploy`

`baori deploy --target gcp` reads the service-account key under the customer's env prefix, checks it with `VerifyAccess`,
makes the location, attaches the environment and deploys. The workstream that wires the command (W10G) calls
`gcp.RegistryLogin` for the push credentials: the user `oauth2accesstoken` and the driver's access token, in memory
only, printing and logging as redacted, and never written to a Docker config file. `gcp.ImageRepository` gives the
repository to push to, `<region>-docker.pkg.dev/<project>/baori/<image>`. Images are always deployed by digest.

## Signing in, and the rights the customer grants

The driver signs in with a service-account key (chief ruling OQ-P). The key file's whole JSON is read from the
environment variable `GOOGLE_SERVICE_ACCOUNT_KEY` under the customer's prefix (credentials source `env` or
`env:<PREFIX>`, as the AWS driver reads its keys). It builds a self-signed JWT with `iss` the account's email, the
`cloud-platform` scope, `aud` `https://oauth2.googleapis.com/token`, and an expiry one hour on, signs it RS256 through
`signing.SignJWT`, and exchanges it at that address. The one hour access token is held in memory, fetched again five
minutes before it expires or after a 401, and prints as redacted. The key file's own `token_uri` is ignored, so the key
can only be sent to Google's token address. No key, token, assertion or provider message reaches an error, a log or a
request body (`TestAC50NoKeyTokenOrAssertionReachesAnErrorARequestBodyOrAPrintedAuth`).

### Least-privilege role

`VerifyAccess` asks `projects/<project>:testIamPermissions` for exactly the permissions the driver calls and names each
one that is not granted. A custom role holding exactly these is enough, plus `roles/iam.serviceAccountUser` on the
service account the services run as and `roles/cloudsql.client` for that account:

`resourcemanager.projects.get`, `run.operations.get`, `run.services.create`, `run.services.get`, `run.services.update`,
`run.services.list`, `run.revisions.get`, `run.revisions.list`, `run.jobs.create`, `run.jobs.get`, `run.jobs.update`,
`run.jobs.list`, `run.jobs.run`, `run.jobs.runWithOverrides`, `iam.serviceaccounts.actAs`,
`cloudsql.instances.create`, `cloudsql.instances.get`, `cloudsql.instances.list`, `cloudsql.instances.update`,
`cloudsql.users.create`, `artifactregistry.repositories.create`, `artifactregistry.repositories.get`,
`artifactregistry.repositories.list`, `artifactregistry.repositories.uploadArtifacts`,
`artifactregistry.repositories.downloadArtifacts`, `cloudscheduler.jobs.create`, `cloudscheduler.jobs.get`,
`cloudscheduler.jobs.update`, `cloudscheduler.jobs.list`, `cloudscheduler.jobs.pause`, `cloudscheduler.jobs.enable`
and `monitoring.timeSeries.list`. The list is `gcp.Permissions()`. `testIamPermissions` takes no wildcard, so the driver
names permissions and never a role, and it cannot tell which extra permissions the account holds: `Extra` is empty.

### Keyless sign-in is debt

Workload Identity Federation (a token exchange at `https://sts.googleapis.com/v1/token`, then impersonation of a service
account) would remove the key file. It needs an identity provider most first deployers lack, so it is recorded here as
debt (chief ruling OQ-P) and not built. Until then the key is a long-lived secret: keep it in the customer's own secret
store, rotate it, and grant it only the role above.

## Standing monthly cost

Everything below is an estimate from the price table in `runtime/internal/drivers/gcp/estimate.go`, for us-central1, as
read on 28 November 2026 (see Sources). It is labelled `estimate` in every output, in US dollars, and it is not a bill.
The free tiers are not subtracted.

| Item                                                        | Monthly estimate |
| ----------------------------------------------------------- | ---------------: |
| Cloud SQL `db-f1-micro` running all month (730 h)           |            $7.67 |
| 10 GiB of Cloud SQL SSD                                     |            $1.70 |
| The minute tick: 43,800 job runs of 3 s at 1 vCPU, 0.5 GiB  |            $2.50 |
| One Cloud Scheduler job                                     |            $0.10 |
| 2 GiB of Artifact Registry images (first 0.5 GiB free)      |            $0.15 |
| **Standing total with no traffic and no warm copy**         | **about $12.12** |
| 100,000 requests of 2 s at 1 vCPU, 1 GiB (assumed)          |            $5.34 |
| **Default estimate (`EstimateCost` with an empty scaling)** |       **$17.45** |

Each warm copy kept with `Reserved` adds the idle minimum-instance rate over a month: about $12.96 for 1 vCPU and 1 GiB.
Network egress, logging and Cloud Monitoring are not included. A stopped instance still bills its disk, and the tick runs while the environment exists, so a stopped environment still
costs its disk and the tick; `Remove` keeps the disk and the instance on purpose.

## Debt and open items

These are the things this driver does not do or has not measured. None is hidden behind a fake's number.

- **G1. Real Google not run.** No test reaches Google Cloud; the fakes play the documented shapes. A sandbox run in a
  throwaway project must still confirm each call, the operation shapes, the `trafficStatuses` of a rolled back service
  and the `invokerIamDisabled` front door.
- **G2. Cloud SQL start time.** The time a stopped instance takes to start after `Wake` is not measured.
- **G3. Quotas.** The project's Cloud Run and Cloud SQL limits are not read.
- **G4. Scheduler regions.** Cloud Scheduler is placed in the same region as the service; a region with no Cloud
  Scheduler is refused by Google and not worked around.
- **G5. WebSockets.** No gateway: a connection ends at Cloud Run and lasts at most the request timeout.
- **G6. Keyless sign-in.** Workload Identity Federation, as above.
- **G7. Memory key.** Not created by this driver; see Secret store.
- **G8. Front door.** The service has `invokerIamDisabled: true`, so any caller can reach it and the guard's own
  authentication is the only gate, as on the AWS HTTP front door; a customer who wants Google IAM in front sets it back.

## Sources

Official Google Cloud pages the driver, its fakes and its price table were read from. Every page was read on
28 November 2026.

- Cloud Run Admin API v2 services, `Service`, `ingress`, `invokerIamDisabled`, `etag`, `trafficStatuses`:
  https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services, read 28 November 2026.
- Cloud Run `IngressTraffic` values: https://docs.cloud.google.com/run/docs/reference/rest/v2/IngressTraffic, read
  28 November 2026.
- Cloud Run revisions, listed newest first: https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.services.revisions/list,
  read 28 November 2026.
- Cloud Run `Volume` with `cloudSqlInstance`: https://docs.cloud.google.com/run/docs/reference/rest/v2/Volume, read
  28 November 2026.
- Cloud Run jobs, `run` with overrides: https://docs.cloud.google.com/run/docs/reference/rest/v2/projects.locations.jobs/run,
  read 28 November 2026.
- Running a Cloud Run job on a schedule: https://docs.cloud.google.com/run/docs/execute/jobs-on-schedule, read
  28 November 2026.
- Cloud Run request timeout and WebSockets: https://docs.cloud.google.com/run/docs/triggering/websockets and
  https://docs.cloud.google.com/run/docs/configuring/request-timeout, read 28 November 2026.
- Cloud Run response streaming: https://docs.cloud.google.com/run/docs/triggering/https-request, read 28 November 2026.
- Cloud Run container contract and SIGTERM: https://docs.cloud.google.com/run/docs/container-contract, read
  28 November 2026.
- Cloud Run CPU allocation: https://docs.cloud.google.com/run/docs/configuring/cpu-allocation, read 28 November 2026.
- Cloud SQL from Cloud Run, the `/cloudsql/<connection>` socket: https://docs.cloud.google.com/sql/docs/postgres/connect-run,
  read 28 November 2026.
- Cloud SQL start, stop and `activationPolicy`: https://docs.cloud.google.com/sql/docs/postgres/start-stop-restart-instance,
  read 28 November 2026.
- Cloud SQL Admin API instances, users and operations: https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/instances,
  https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/users and
  https://docs.cloud.google.com/sql/docs/postgres/admin-api/rest/v1/Operation, read 28 November 2026.
- Cloud SQL IAM database authentication: https://docs.cloud.google.com/sql/docs/postgres/authentication, read
  28 November 2026.
- Artifact Registry repository create: https://docs.cloud.google.com/artifact-registry/docs/reference/rest/v1/projects.locations.repositories/create,
  read 28 November 2026.
- Artifact Registry Docker login, the user `oauth2accesstoken`: https://docs.cloud.google.com/artifact-registry/docs/docker/authentication,
  read 28 November 2026.
- Cloud Scheduler jobs, `httpTarget`, `oauthToken` and `oidcToken`: https://docs.cloud.google.com/scheduler/docs/reference/rest/v1/projects.locations.jobs,
  read 28 November 2026.
- Cloud Resource Manager `projects:testIamPermissions`: https://docs.cloud.google.com/resource-manager/reference/rest/v3/projects/testIamPermissions,
  read 28 November 2026.
- Service-account keys and the JWT bearer grant: https://docs.cloud.google.com/iam/docs/keys-create-delete, read
  28 November 2026.
- Cloud Monitoring `timeSeries.list`: https://docs.cloud.google.com/monitoring/api/ref_v3/rest/v3/projects.timeSeries/list,
  read 28 November 2026.
- Prices: https://cloud.google.com/sql/pricing, https://cloud.google.com/run/pricing,
  https://cloud.google.com/scheduler/pricing and https://cloud.google.com/artifact-registry/pricing, read
  28 November 2026.
