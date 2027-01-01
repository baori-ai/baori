# The DigitalOcean driver

The DigitalOcean driver is an implementation of the B28 driver contract (`runtime/internal/drivers`), built in
change 01M8HT3D7RWRDKE506V8H6E9JV on 28 November 2026. It runs a Baori runtime in the customer's own DigitalOcean
account: the runtime image as one App Platform service component, pulled from the DigitalOcean Container Registry (DOCR)
by digest, the run database and the front desk table in one Managed PostgreSQL cluster, and one DigitalOcean Project per
location that holds everything the driver makes. It lives in `runtime/internal/drivers/digitalocean` and passes the
shared driver suite in `runtime/internal/drivers/drivertest`, unchanged, on `httptest` fakes of the documented shapes.

There is no SDK. Every call is plain HTTPS to `https://api.digitalocean.com/v2` through the shared client in
`runtime/internal/drivers/rest`, which retries only 429 and 5xx answers, caps every answer, refuses a non-local host in a
test run and keeps a bearer token out of every error and log line. The endpoint seam is
`BAORI_DRIVERS_DIGITALOCEAN_ENDPOINT`, empty in production. Cloud words stay inside the driver's package.

B28 asks every driver to answer the capability questions in its own documentation before it is built. These are the
DigitalOcean driver's answers. Every source below was read on 28 November 2026. Where the official pages say nothing, the
answer says so and the number is an open item at the end; no fake's number is reported as a real DigitalOcean result.

## Capability questions

### Database reach without standing network cost

The app reaches a Managed PostgreSQL cluster in the same region. The cluster has a public address that accepts TLS only,
and the driver makes the App Platform app the cluster's one trusted source (firewall rule type `app`, through
`PUT /v2/databases/{id}/firewall`), so nothing else can connect. The app is given the connection as the bind variables
`${desk.DATABASE_URL}` and `${desk.CA_CERT}`, which the platform fills as `BAORI_DATABASE_URL` and `BAORI_DATABASE_CA`,
and `PGSSLMODE=verify-full`, with `BAORI_TARGET=digitalocean`. `BAORI_DATABASE_URL` is the one setting name the guard
opens its store and front desk on, on every cloud (chief ruling OQ-M). The url the platform fills says
`sslmode=require`, but when `BAORI_DATABASE_CA` is set the guard opens the url as `verify-full` whatever it says: the
server's certificate must chain to that CA alone and name the url's host, over TLS 1.2 or later, so the password is
never sent to a server that cannot show the cluster's certificate. A CA setting that holds no PEM certificate refuses
the guard's start, naming the setting. No NAT gateway, no
load balancer and no other network resource that costs money while idle is made. The cluster is the smallest one:
`db-s-1vcpu-1gb`, one node, 15.15 USD a month. Sources: the database security page
(https://docs.digitalocean.com/products/databases/postgresql/how-to/secure/, TLS in transit and trusted sources), the
App Platform environment variables page
(https://docs.digitalocean.com/products/app-platform/how-to/use-environment-variables/, the `${db.DATABASE_URL}` and
`${db.CA_CERT}` bind variables), and the managed database pricing page
(https://www.digitalocean.com/pricing/managed-databases, 1 GiB, 1 vCPU, 15.15 USD).

### Database pause and wake time

The cluster cannot pause. DigitalOcean has no stop or pause call for a Managed Database, so it runs, and bills, all the
time. Wake time is zero because nothing sleeps. `Sleep` and `Wake` return `drivers.ErrNotSupported` and say why. The
driver never deletes the cluster. Source: the managed database pages and the `digitalocean/openapi` specification
(`specification/resources/databases`, read 28 November 2026), which list create, resize, backups and delete but no pause.

### Front desk store

The front desk is the desk table in the run database, the same code path as the other clouds. No Valkey cluster is made:
it would add 15 USD a month for a store the run database already gives.

### Invocation ceiling and streaming

App Platform runs a container, not a function: the app is a long-running process with no invocation ceiling of its own,
so a run lasts as long as its own deadlines allow, and a caller who waits follows B25 (an answer within about 25 seconds,
then a streaming address). Functions cannot run container images (Go, Node, PHP and Python runtimes only, a 15 minute
limit), so they are not used. Source: the App Platform limits page
(https://docs.digitalocean.com/products/app-platform/details/limits/): images must be Linux AMD64, there is no limit on
image size, file uploads time out after 600 seconds, and HTTP/2 is downgraded to HTTP/1.1 unless the app speaks it.
The official limits page states no request timeout; a figure of about 100 seconds comes from community reports only
and is an open item to measure.

### WebSockets

The limits page (read 28 November 2026) neither promises nor refuses WebSockets, so the driver relies on none. Live
updates use the runtime's built-in event stream (server-sent events with `seq` and a heartbeat) or the Pusher-protocol
broadcaster, the same as the server driver. Whether the edge keeps a long stream open is an open item to measure.

### One-time and repeating wakes

One instance always runs, so wakes tick from the always-on in-process loop of the guard (change OQ-N and OQ-O (a)). The
driver arms nothing in the cloud: `Schedule` and `Unschedule` go through the `wakes.Scheduler` the driver is given,
`wakes.Inside` unless another is set, and a repeating wake must be a whole number of minutes. App Platform has a
scheduled job (`kind: SCHEDULED` with a cron expression), but its minimum is every 15 minutes and no call starts a job
on demand, so it cannot give a one-time wake at a chosen time. Source:
https://docs.digitalocean.com/products/app-platform/how-to/manage-jobs/ ("minimum every 15 minutes").

### Queue

No outside queue. Runs queued for later wait in the run database, and the guard's own loops take them in order.

### Secret store

DigitalOcean has no separate secrets manager. The memory key is an app spec variable of type `SECRET`: the platform
encrypts it on first submission and gives back an `EV[...]` value. The driver sends the plain key once, at the app's
creation, then reads the app back, and every later update starts from the spec as it was read, so only the encrypted
`EV[...]` value is ever sent again, never the plain one. The platform decrypts it for the app at run time, and a team
member who can open the app's console can read it, as DigitalOcean's page warns. Source:
https://docs.digitalocean.com/products/app-platform/how-to/use-environment-variables/ ("Encrypt Environment
Variables") and the `app_variable_definition` model in the openapi specification.

### Object store lifecycle

None. The change ruled that no object storage is made (OQ-S), so there is no Spaces bucket and no lifecycle rule, and the
fixed monthly cost has no Spaces line. If an object store is wanted later, Spaces is S3 compatible (a 5 USD a month
base) and lifecycle rules go through the S3 `PutBucketLifecycleConfiguration` call.

### Account concurrency limits and reserved capacity

An app holds at most 250 containers (`instance_count`), and the driver sets exactly one: a count of zero is not allowed,
and scale to zero (`inactivity_sleep`, 10 minutes to 24 hours) is a private preview that DigitalOcean support must
enable, so it is not used. Source: the limits page and https://docs.digitalocean.com/products/app-platform/how-to/scale-to-zero/.
The runtime keeps its own lanes inside the one instance. `ApplyScaling` changes the instance size, never the count.

## How the methods behave

| Method              | What the DigitalOcean driver does                                                                                                                                                                                                                 |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `VerifyAccess`      | Reads `GET /v2/account`, then one cheap read for each scope it needs, and names each scope a 403 shows missing (see below). It never gives the token back.                                                                                        |
| `CreateLocation`    | Finds or makes the account's project for the region (its description keeps the location tags) and the account's Basic container registry.                                                                                                         |
| `AttachEnvironment` | Makes the smallest Managed PostgreSQL cluster, waits until it is online, makes the app on the base image pinned by digest, and makes the app the cluster's trusted source. A second call changes nothing and never changes a setting already set. |
| `Deploy`            | Checks the cosign signature with `imagesig` before any call, then sends the app's spec with the new image by digest and waits for the deployment.                                                                                                 |
| `ApplyScaling`      | Picks the smallest App Platform size that holds `MemoryMB` and lifts maintenance mode. Lanes, `Reserved` and `SleepAfter` change nothing: one instance always runs.                                                                               |
| `Wake` / `Sleep`    | `drivers.ErrNotSupported`: one instance always runs and the database cannot pause.                                                                                                                                                                |
| `Schedule`          | Hands the wake to the in-process loop through the given `wakes.Scheduler`; `Unschedule` cancels it.                                                                                                                                               |
| `Pause` / `Stop`    | `drivers.ErrNotSupported`: pausing one agent or run is a B7 control the runtime console applies in the run database.                                                                                                                              |
| `EmergencyStop`     | Puts the app in maintenance mode, so every inbound call gets DigitalOcean's offline page. The instance keeps running, so runs already going and the guard's own wakes continue until the runtime's controls stop them.                            |
| `Health`            | Reads the app and its active deployment: `live`, `deploying`, `not-deployed`, `stopped` (maintenance mode) or `missing`.                                                                                                                          |
| `Metrics`           | The instance size and count from the spec, and the last CPU and memory use from the monitoring API (scope `monitoring:read`). There is no request count; the runtime counts requests itself.                                                      |
| `EstimateCost`      | Works the fixed monthly cost out from a static price table dated 28 November 2026, always labelled `estimate`, with every assumption in its basis.                                                                                                |
| `Inventory`         | Lists the location's project resources (`GET /v2/projects/{id}/resources`), by URN such as `do:app:<id>` and `do:dbaas:<id>`. An app cannot be tagged, so the project is the grouping.                                                            |
| `Remove`            | Deletes the app and **never deletes the database** or the registry. It refuses with `drivers.ErrPinned` while a run pins a release, since an app's deployments go with it, and lists the database as kept data.                                   |

## Credentials and scopes

The token is a DigitalOcean personal access token with custom scopes, read from the environment at the key
`DIGITALOCEAN_ACCESS_TOKEN`, or under a prefix with the credentials source `env:<PREFIX>`, as the AWS driver does
(`env:ACME_` reads `ACME_DIGITALOCEAN_ACCESS_TOKEN`). It is held in memory only, in a `rest.Token` that prints and logs
as `[redacted]`, and is never written to a file, a state record, a release record or an error. A missing token is refused
naming the key to set, not a value. Keyless sign in is tech debt (OQ-P).

DigitalOcean has no call that lists a token's scopes, so `VerifyAccess` reads and watches for 403 answers. Each read
needs one scope, and a 403 names it:

| Read                                             | Scope named when refused |
| ------------------------------------------------ | ------------------------ |
| `GET /v2/account`                                | `account:read`           |
| `GET /v2/apps`                                   | `app:read`               |
| `GET /v2/projects`                               | `project:read`           |
| `GET /v2/databases`                              | `database:read`          |
| `GET /v2/registry` (404 means none yet)          | `registry:read`          |
| `GET /v2/monitoring/metrics/apps/cpu_percentage` | `monitoring:read`        |

A 401 is a token DigitalOcean does not know, reported as such. The writes the driver makes cannot be tried without a
change, so give the token these too and the first attach finds a gap: `app:create`, `app:update`, `app:delete`,
`project:create`, `project:update`, `project:assign_resource`, `database:create`, `database:update`, `registry:create`
and `registry:update`. Source: https://docs.digitalocean.com/reference/api/scopes/.

## After an upgrade

An environment deployed before environments had an owner is refused as `deploy-environment-unclaimed` on its next deploy,
and nothing is changed. If it is yours, run the same `baori deploy` command once with `--claim-environment`, and without
`--application`. Its id, runs and secrets stay. See [whose environment it is](aws.md#whose-environment-it-is).

## Live mode

A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment: no model and no vendor is
called, and nothing real is sent or changed. No deploy sets it, and `baori deploy` has no flag for it. The guard's start
line says which mode it serves in (`mode=fakes` or `mode=live`), so read it in the log before you trust an answer.

Set it as an environment variable of the `agent` service in the app's settings, with the scope run time. DigitalOcean
makes a new deployment with it. A later deploy sends the app's spec back with only the image changed, so the variable
stays. A rollback goes back to an earlier deployment, so look at the variable again after one.

## Deploy, pinned versions and rollback

Only the plan is pinned. A waiting run keeps the plan it started with, but its next step runs on the code of the release that is live then. Continuing on the version a run started on works on AWS alone ([TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y](../instructions/tech-debt/TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y.md)).

A deploy checks the image first with `runtime/internal/imagesig`: an image named by tag only, an unsigned image, one
signed with another key, or a payload naming another digest is refused before the driver sends a single call. Then the
app's spec is sent back with the service's image set to `registry_type: DOCR`, the repository and the digest, and never a
tag and never `deploy_on_push` (which DigitalOcean allows only with a tag). The image must be named
`registry.digitalocean.com/<registry>/<repository>@sha256:<digest>`; an image anywhere else is refused. Deploying the
digest that already runs sends nothing.

Rollback uses `POST /v2/apps/{id}/rollback`, with `skip_pin: true` so the app is not left pinned and the next deploy is
not blocked, after `POST /v2/apps/{id}/rollback/validate` agreed. A refused validation names DigitalOcean's condition
code (for example `exceeded_revision_limit`) and nothing else. Only the newest 10 successful deployments of an app can be
rolled back to, in the same region and with the same database configuration, and a rollback does not restore database
data. So `Release.Kept` lists the digests a run pins that are still among those ten, `Rollback` goes to the newest earlier
pinned one, and `RollbackTo` refuses a digest beyond the ten with a sentence that ends with the way back: redeploy the
earlier commit with `baori deploy`. Sources: https://docs.digitalocean.com/products/app-platform/how-to/manage-deployments/
("roll back to any of the ten most recent successful deployments") and the `apps_create_rollback` and
`apps_validate_rollback` operations in the openapi specification.

### Deploy flags (change 01M8HT3D7RWRDKE506V8H6E9JV)

`baori deploy --target digitalocean --environment <name> --region <region> --credentials env|env:<PREFIX> --sign-key <key>`. `--account` is optional and names the DigitalOcean project. Under the prefix: `DIGITALOCEAN_ACCESS_TOKEN`. `BAORI_DIGITALOCEAN_BASE_IMAGE` is `registry.digitalocean.com/<registry>/<repo>`; a region looks like `ams3`. A missing key stops the deploy with `deploy-access-missing`, naming exactly `<PREFIX>KEY`, before any cloud change. The push runs `CreateLocation` first so the registry exists, and the registry login stays in memory. `baori rollback --target digitalocean [--digest <digest>]`, with the same cloud flags and `--sign-key` (rollback is its own command by AF-D122 and AF-D164, so `baori deploy` has no `--rollback`), redeploys a kept release from `.baori/releases/digitalocean-<environment>.json` with no build, push or sign: Go checks the record again, calls `RollbackTo`, and when the driver cannot, deploys the kept image by digest. The schema refusal of a rollback works only once the pin carries a schema, which no deploy records today (TD-01M8J666415WVVQWEGWEMKMX3A). The connector is not installed on this target (TD-01M8J661819DD3001M9W4FFP6H), and the base image an attach starts runs unsigned until the first deploy (TD-01M8J66C328V11G6D349Q4YVSQ).

## How the app starts the guard

The runtime image's own entrypoint is the Lambda base's script, which without the Lambda Runtime API starts the runtime
interface emulator on port 8080, so the guard would never serve. The service's spec sets
`run_command: /var/task/bootstrap serve`, the bootstrap's long-running serve form, which starts the guard and the worker
and serves on `PORT`. App Platform sets `PORT` to the service's `http_port` when the app does not set it (app spec
reference, `http_port`: "If there is not an environment variable with the name PORT, one will be automatically added
with its value set to the value of this field"). The app spec reference says only that `run_command` is "an optional run
command to override the component's default"; the container images and manage services pages say "For Dockerfile-based
builds, entering a run command overrides the Dockerfile's entrypoint". Sources, read 29 November 2026:
https://docs.digitalocean.com/products/app-platform/reference/app-spec/,
https://docs.digitalocean.com/products/app-platform/how-to/deploy-from-container-images/ and
https://docs.digitalocean.com/products/app-platform/how-to/manage-services/. Named limit: the official pages state the
entrypoint override in a Dockerfile build's words and not for a prebuilt image from DOCR, and the driver is proven on
fakes only, so that the run command replaces the Lambda base entrypoint on an image component is still to be confirmed
on a live account (TD-01M8HYA8RKMGMMXM4X51RVJGNH). If it does not, the image needs an entrypoint of its own for the
three container clouds.

## Registry login

`CreateLocation` makes the Basic container registry (5 USD a month, one registry, five repositories, 5 GiB; source
https://docs.digitalocean.com/products/container-registry/details/pricing/) when the account has none. `RegistryLogin`
gives push credentials for the deploy tool: `GET /v2/registries/{name}/docker-credentials?read_write=true&expiry_seconds=N`,
a day at most, falling back to the deprecated `GET /v2/registry/docker-credentials` only when the new address answers 404. The password is a `rest.Token`, held in memory only, never in a Docker config file.

## Cost

One instance always runs and the database cannot pause, so the monthly cost does not fall to zero when nothing is called.
This is a dated estimate, read from DigitalOcean's pricing pages on 28 November 2026, not a bill:

| Item                                             | USD a month |
| ------------------------------------------------ | ----------: |
| App Platform `apps-s-1vcpu-0.5gb`, one container |        5.00 |
| Managed PostgreSQL `db-s-1vcpu-1gb`, one node    |       15.15 |
| Container Registry, Basic                        |        5.00 |
| Object storage                                   |        0.00 |
| **Total, fixed**                                 |   **25.15** |

The ruling gave about 30 USD; that figure counted a 5 USD Spaces bucket, which OQ-S removed, so the honest number is
25.15. A larger instance costs more: `apps-s-1vcpu-1gb` 12 USD, `apps-s-1vcpu-2gb` 25 USD and `apps-s-2vcpu-4gb` 50 USD
(https://docs.digitalocean.com/products/app-platform/details/pricing/). Bandwidth beyond each size's allowance, database
storage beyond 10 GiB and the model providers' own charges are not in it. A 512 MiB instance may be too small for a busy
runtime; set `Size` to a larger one.

## Open items

- The request timeout, WebSocket and server-sent event behaviour of the App Platform edge are not stated on the official
  limits page. Measure them in a real account before promising a streaming answer.
- Scale to zero is a private preview; if DigitalOcean opens it, `Sleep` and `Wake` can be revisited.
- The driver was proven on `httptest` fakes of the shapes in the openapi specification. A run against a real DigitalOcean
  account is still to be measured.
