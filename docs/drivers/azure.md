# The Azure driver

The Azure driver is the fourth implementation of the B28 driver contract (`runtime/internal/drivers`), built in change
01M8HT3D7RWRDKE506V8H6E9JV. It runs a Baori runtime in the customer's own Azure subscription: the agent as an Azure
Container Apps app on the Consumption plan in multiple revision mode, long runs and wakes as Container Apps jobs, the run
database on Azure Database for PostgreSQL Flexible Server (Burstable B1ms, the smallest), the front desk as the desk table
in that same Postgres, and the images in an Azure Container Registry Basic. It lives in `runtime/internal/drivers/azure`
and passes the shared driver suite in `runtime/internal/drivers/drivertest` unchanged, the same suite the server driver
and the AWS driver run.

Every call is plain HTTPS through `runtime/internal/drivers/rest`: retry of 429 and 5xx only, polling of the
`Azure-AsyncOperation` and `Location` operation addresses after their `Retry-After`, a token cache that signs in again
shortly before expiry, and `If-Match` entity tags. There is no Azure SDK. Cloud words stay inside
`runtime/internal/drivers/azure`; nothing in Baori's core assumes Azure.

The endpoints come from three seams, all empty in production: `BAORI_DRIVERS_AZURE_ENDPOINT` (Azure Resource Manager,
`https://management.azure.com`), `BAORI_DRIVERS_AZURE_LOGIN_ENDPOINT` (`https://login.microsoftonline.com`) and
`BAORI_DRIVERS_AZURE_REGISTRY_ENDPOINT` (`https://<registry>.azurecr.io`). In a test run every client refuses an address
that is not localhost or a loopback address, so CI never reaches real Azure.

B28 asks every driver to answer the capability questions in its own documentation before it is built. These are the
Azure driver's answers. The sources are listed at the end, each with the date it was read. Anything not confirmed on a
Microsoft page is an open item below, with what would confirm it on a live account. No number here is a measurement of
real Azure.

## Capability questions

### Database reach without standing network cost

The run database is Azure Database for PostgreSQL Flexible Server, Burstable `Standard_B1ms`, version 16, 32 GB, one zone,
no high availability, reached over its public endpoint with TLS (Azure enforces TLS). The environment is not put in a
virtual network, so there is no NAT gateway, no private endpoint and no other network resource that costs money while
idle. One firewall rule, `AllowAzureServices` (0.0.0.0 to 0.0.0.0), lets Azure services in; a customer who wants a
narrower rule changes it themselves. That rule is recorded as debt: a rule per outbound address of the managed
environment is tighter, and takes a step the first deploy does not need.

The B1ms allows 50 connections, 35 for users (the 15 left are reserved). So the pool is small and fixed:
`BAORI_STORE_MAX_OPEN_CONNS=3` per replica (the guard's own pool setting), at most 8 lanes (replicas), 24 connections, which leaves room for the two jobs.
`ApplyScaling` refuses more than 8 lanes and says why.

### Database pause and wake time

Azure has no pause and no serverless PostgreSQL. The one lever is `stop` and `start` of the server's compute. `Sleep`
calls stop and `Wake` calls start, each waited on through the operation address. Neither is ever called automatically:
the guard does not stop its own database, because the wake time of a start is not documented and a run waiting on a
stopped database would fail. Azure starts a stopped server again by itself after seven days. A stopped server bills no
compute and keeps its storage. A `Wake` of a server that is already running counts as woken (`ServerIsNotStopped`).
Start can also fail in a region with no capacity, which Microsoft says is not guaranteed to succeed. The measured wake
time is an open item.

### Front desk store

The front desk is the desk table in the run database (`runtime/internal/store/sqlstore/desktable`), the same one the
server driver uses when its store is durable. There is no Table Storage, Cosmos DB or other front desk service, so the
environment has no second data store to price or to keep. The guard opens its store, and so its front desk, on the
whole url in `BAORI_DATABASE_URL` (chief ruling OQ-M, one setting name on every cloud), read because `BAORI_TARGET=azure`
and no compiled store config names another key. The url holds the administrator password, so it is the Container Apps
secret `database-url` the setting references (`secretRef`), never a plain-text setting, and the memory key is the secret
`memory-key` read as `BAORI_MEMORY_KEY`. The guard asks for a verified certificate (`sslmode=verify-full`).

### Invocation ceiling and streaming

An HTTP request through the Container Apps ingress times out at 240 seconds, and Baori answers within 25 seconds
(chief ruling OQ-O (c), `jobrun.AnswerWithin`), well inside it. A run that needs longer goes on in a Container Apps job:
the run job is a manual job whose execution timeout (`replicaTimeout`) is 30 minutes, and `Jobs.Invoke` starts one
execution for one wake at once. Split rule 3 hands the run over before the execution ends, using the execution's start
plus its timeout as the invocation end (`jobrun.Execution.End`).

When Azure stops an execution it sends SIGTERM. `azure.Stopper` takes that signal through an injected channel, cancels
the step in flight, waits for the step to return and save its result, and then calls `OnStop`, which arms exactly one
continue wake. A second signal does nothing more, and a step that ends first arms nothing. The guard wake in the job
does the same through `jobrun.Execution.Drive` and `jobrun.Continue` (`runtime/cmd/guard/wakecmd.go`): the job's
timeout reaches it as `--time-left`, the stop signal lets go of every running run's lease this process holds, and one
continue wake is armed for when any lease it renewed has lapsed (`runlock.Term` later), so the next execution resumes
the run from its record. A step that answers before the process ends keeps its result.

Every job and the app set their container command to `/var/task/bootstrap`, since the image's own entrypoint is the
Lambda base script, which ignores arguments. The bootstrap passes a job's arguments to the guard beside the worker
(`runtime/cmd/bootstrap/pass.go`), with the image's store, plans, entries and worker flags, and hands SIGTERM on to it.

Server-sent events through the ingress are not confirmed on a Microsoft page, so they are not promised. The ingress
supports HTTP/1.1, HTTP/2, WebSocket and gRPC. Whether an idle event stream is cut before 240 seconds needs a live test;
until then callers who wait follow B25 (an answer within about 25 seconds, then a polling address).

### WebSockets

The Container Apps ingress supports WebSocket, so a live-update socket can be served by the app. The built-in event
stream and the Pusher-protocol broadcaster work as on the server driver. The driver creates no separate WebSocket
resource. A replica holding a socket counts as running for scale, so a long socket keeps a replica billed.

### One-time and repeating wakes

Wakes are held wakes in the run database, fired by one repeating Container Apps job (chief ruling OQ-N). The driver
creates exactly that one job at attach: `<environment>-due`, trigger type Schedule, cron `*/1 * * * *` (every minute, in
UTC), container command `/var/task/bootstrap` with the arguments `wake --due --time-left 30m0s`
(`jobrun.ArgsOf`, the same form as Google Cloud's). The run job's execution for one wake runs `wake --wake <wake JSON>
--time-left 30m0s` (`jobrun.InvokeArgs`). `Schedule` and `Unschedule` go to the held-wakes scheduler (W11) given in the driver's
`Config.Held`, which upserts and cancels by name, so a one-time wake never needs a job of its own and nothing needs
cleaning up. With no held-wakes scheduler wired, both say `ErrNotSupported` and arm nothing. Azure has no one-shot timer,
which is why this is the design. A repeating wake must repeat every whole number of minutes dividing an hour, hourly or
daily, as on AWS. A wake can be late by up to a minute plus the job's start time. The job history keeps the last 100
executions.

The driver also keeps the run job, `<environment>-run`, a manual job. It is not a timer: it is the way a request that
reached its 25 seconds, or a branch wake, starts a long execution at once.

### Queue

No outside queue. Runs queued for later wait in the run database, and the due job and the app take them in order. A
crash loses nothing the run database holds.

### Secret store

The memory key and the database administrator password are made once at attach and held only as Container Apps secrets
and as the Postgres administrator password. Azure never returns a secret's value from a read, so a later deploy never
sends one again and a second attach never replaces one. The app and both jobs read them as environment variables with
`secretRef`. Customer secrets for the agent's connections stay where the customer keeps them and are not read by the
driver.

The driver's own credential is an Entra service principal's client secret, read from the environment by prefix, as the
AWS driver reads its keys: with the source `env` the four values are `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`,
`AZURE_CLIENT_SECRET` and `AZURE_SUBSCRIPTION_ID`, and with `env:ACME_` they are `ACME_AZURE_TENANT_ID` and so on. They are
read when a call is signed, held in memory only, never written to a state file, a release file, a log or an error, and a
token prints as `[redacted]`. The bearer token goes only in the `Authorization` header. A sign-in that is refused names the
OAuth error code and nothing else.

Keyless federation, a workload identity federation credential instead of a client secret, is recorded as debt. It removes
the one long-lived secret, and the Entra token request takes a `client_assertion` instead of `client_secret`.

### Object store lifecycle

There is no object storage (chief ruling OQ-S). Large values stay in the run database, so there is no lifecycle rule to
keep, and what the retention settings expire is removed by the guard's own sweep. `Remove` never deletes any of it.
`Inventory` finds everything by the tags on the resources in the location's resource group.

### Account concurrency limits and reserved capacity

Lanes are the app's most replicas (`maxReplicas`, at most 8 here to fit the database's connections), `Reserved` is the
fewest replicas (`minReplicas`, kept warm), and the memory is set with the vCPU Container Apps pairs with it (0.25 vCPU
for each 512 MB, up to 4 vCPU and 8192 MB). `SleepAfter` is Container Apps' own: a replica with no traffic scales to zero.
Any scaling change makes a new revision of the image now serving, so a rollback's choice is kept. Subscription core quotas
apply, and Azure answers a managed environment that exceeds them with a quota error the customer asks Microsoft to raise.
`EstimateCost` is always labelled an estimate, from a dated static table (below).

## How the methods behave

| Method              | What the Azure driver does                                                                                                                                             |
| ------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `VerifyAccess`      | Signs in, reads the service principal's permissions from `Microsoft.Authorization`, evaluates `actions` and `notActions` wildcards, and names each action missing.     |
| `CreateLocation`    | Creates the resource group, a user-assigned pull identity with the AcrPull role on the registry, the Container Registry Basic and the managed environment, all tagged. |
| `AttachEnvironment` | Creates the database server, the due and run jobs and the app; see below. A second attach changes nothing.                                                             |
| `Deploy`            | Checks the cosign signature first, then patches the app's image by digest with `If-Match`; see below.                                                                  |
| `ApplyScaling`      | Lanes are `maxReplicas`, `Reserved` is `minReplicas`, `MemoryMB` sets memory and its paired vCPU.                                                                      |
| `Wake` / `Sleep`    | Start / stop of the database server. Never automatic.                                                                                                                  |
| `Schedule`          | Hands the wake to the held-wakes scheduler; `Unschedule` cancels it. No job is created.                                                                                |
| `Pause` / `Stop`    | `ErrNotSupported`: pausing one agent or run is a B7 control the runtime console applies in the run database.                                                           |
| `EmergencyStop`     | Deactivates every active revision and parks the due job on 31 February. Nothing is deleted. A later deploy starts a new revision, since Azure has no cap that stays.   |
| `Health`            | Reads the app and its serving revision without starting anything: `live`, `not-deployed`, `missing` or `failed`.                                                       |
| `Metrics`           | Reads the revisions and the scale as numbers: active revisions, replicas now, least and most replicas.                                                                 |
| `EstimateCost`      | A dated static price table, labelled `estimate`, rounded to the cent, with every assumption in its basis.                                                              |
| `Inventory`         | Lists the group's resources tagged `baori:managed`, filtering by tag in the driver because Azure drops tags from a tag-filtered answer.                                |
| `Remove`            | Deletes the two jobs and the app, trying each even when one fails; keeps the database server and the registry, and lists them.                                         |

Every create is idempotent: a PUT of the same resource, a conflict on a role assignment counted as created, and an
attach that finds the app already there stops before changing anything. A call retries only throttling and server errors
under an overall deadline.

## After an upgrade

An environment deployed before environments had an owner is refused as `deploy-environment-unclaimed` on its next deploy,
and nothing is changed. If it is yours, run the same `baori deploy` command once with `--claim-environment`, and without
`--application`. Its id, runs and secrets stay. See [whose environment it is](aws.md#whose-environment-it-is).

## Live mode

A deployed image serves on fakes until `BAORI_GUARD_MODE=live` is set in its environment: no model and no vendor is
called, and nothing real is sent or changed. No deploy sets it, and `baori deploy` has no flag for it. The guard's start
line says which mode it serves in (`mode=fakes` or `mode=live`), so read it in the log before you trust an answer.

Set it in three places, since each keeps its own environment variables: the container app of the environment, its
`<environment>-due` job and its `<environment>-run` job. On the app, a changed variable makes a new revision, and it is
live when the traffic goes to the latest revision, as it does after a deploy. After a rollback the traffic stays on the
chosen revision until the next deploy. Set on the app alone, a run a schedule starts would still be on fakes. A later
deploy changes the image and keeps the variables of the app and of both jobs.

## Deploy, pinned revisions and rollback

Only the plan is pinned. A waiting run keeps the plan it started with, but its next step runs on the code of the release that is live then. Continuing on the version a run started on works on AWS alone ([TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y](../instructions/tech-debt/TD-01MB44YXXMM8VF2ZCYKCYAFQ3Y.md)).

A deploy checks the image first with `runtime/internal/imagesig`, the check the AWS driver uses: an unsigned image, one
signed with another key, one named by tag only, or a payload naming another digest is refused before any call. Then it
reads the app and its entity tag, patches the container's image to `repository@sha256:...` and sends the tag as
`If-Match`. If another deploy reached the app first Azure answers 412, and the driver returns `ErrConcurrent` and changes
nothing, so two concurrent deploys fail loudly rather than the last one winning. All traffic goes to the new revision
(`latestRevision`). The due and run jobs are pointed at the same image.

Earlier revisions a run still pins are kept running and listed in `Release.Kept`. The others are deactivated, never
deleted, so an unpinned old revision can be activated again. `Rollback` sends all traffic, with the app's entity tag as
`If-Match`, to the newest earlier revision a run pins, and says `ErrNothingKept` (naming the recovery) when none is.
`RollbackTo(digest)` does the same for the digest a verified release record names, activating the revision first when it
was deactivated, and changes nothing when that revision already serves. `Remove` refuses with `ErrPinned`, touching
nothing, while a run pins a revision, since the revisions go with the app.

Before its first signed deploy an app holds the base image given in `BAORI_AZURE_BASE_IMAGE`, Baori's own runtime base
image. It is the one image the driver runs without a signature check, and an attach with none set is refused.

The ETag and `If-Match` on a Container Apps update are the Azure Resource Manager convention. The Container Apps page does
not list an etag field, so it is an open item to confirm on a live account that a stale `If-Match` is answered 412.

### Deploy flags (change 01M8HT3D7RWRDKE506V8H6E9JV)

`baori deploy --target azure --environment <name> --region <region> --credentials env|env:<PREFIX> --sign-key <key>`. `--account <subscription id>` is optional and defaults to `<PREFIX>AZURE_SUBSCRIPTION_ID`. Under the prefix: `AZURE_TENANT_ID`, `AZURE_CLIENT_ID`, `AZURE_CLIENT_SECRET`, `AZURE_SUBSCRIPTION_ID`. `BAORI_AZURE_BASE_IMAGE` is `baori<first 12 hex of sha256(subscription, region)>.azurecr.io/<repo>`. A missing key stops the deploy with `deploy-access-missing`, naming exactly `<PREFIX>KEY`, before any cloud change. The push runs `CreateLocation` first so the registry exists, and the registry login stays in memory. `baori rollback --target azure [--digest <digest>]`, with the same cloud flags and `--sign-key` (rollback is its own command by AF-D122 and AF-D164, so `baori deploy` has no `--rollback`), redeploys a kept release from `.baori/releases/azure-<environment>.json` with no build, push or sign: Go checks the record again, calls `RollbackTo`, and when the driver cannot, deploys the kept image by digest. The connector is not installed on this target (TD-01M8J661819DD3001M9W4FFP6H), and the base image an attach starts runs unsigned until the first deploy (TD-01M8J66C328V11G6D349Q4YVSQ).

## Remove and an attach that fails part way

`Remove` stops the app and the two jobs and keeps every piece of data: the database server (the run database and the
front desk) and the registry with its images. It never deletes either, and the managed environment, the identity and the
resource group are shared by the location and stay. A piece already gone counts as stopped, so a second `Remove` gives the
same answer. An attach that fails part way gives the environment's reference with the error and undoes nothing; `Remove`
on that reference stops whatever the attach made, and a later attach resets the database password and makes the rest.

## The registry and the push

`CreateLocation` makes the registry, an Azure Container Registry Basic named `baori` plus twelve hex digits of a digest of
the subscription and region (the name must be unique across Azure). Admin user and anonymous pull are off. The app and the
jobs pull with a user-assigned identity that holds AcrPull on the registry.

The push signs in without Docker's config file. `RegistryLogin(ctx, location)` gives the server, the fixed user name
`00000000-0000-0000-0000-000000000000` and a refresh token from the registry's `POST /oauth2/exchange` with the Entra token.
`RegistryPushToken(ctx, location, repository)` exchanges it at `POST /oauth2/token` for the access token one repository's
push and pull need. Both are `rest.Token` values that print as `[redacted]`, held in memory, never written to a Docker
config file, a state file or a release file. The deploy command (W10G) calls these two functions. The service principal
needs `Microsoft.ContainerRegistry/registries/push/write` and `pull/read` data actions (the AcrPush role) for the push.

## The rights the customer grants

`azure.Needed()` and `azure.NeededData()` are every action the driver calls, and `VerifyAccess` evaluates exactly those
lists against the permissions Azure reports. A least-privilege custom role with these actions, assigned on the
subscription, is all a customer's service principal needs:

| Provider                      | Actions                                                                                                                                                                                                                                                                                 |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Microsoft.Resources`         | `subscriptions/resourceGroups/read`, `subscriptions/resourceGroups/write`, `subscriptions/resources/read`                                                                                                                                                                               |
| `Microsoft.ManagedIdentity`   | `userAssignedIdentities/read`, `userAssignedIdentities/write`, `userAssignedIdentities/assign/action`                                                                                                                                                                                   |
| `Microsoft.Authorization`     | `roleAssignments/read`, `roleAssignments/write`, `permissions/read`                                                                                                                                                                                                                     |
| `Microsoft.ContainerRegistry` | `registries/read`, `registries/write`; data actions `registries/push/write`, `registries/pull/read`                                                                                                                                                                                     |
| `Microsoft.App`               | `managedEnvironments/read`, `managedEnvironments/write`, `containerApps/read`, `containerApps/write`, `containerApps/delete`, `containerApps/revisions/read`, `revisions/activate/action`, `revisions/deactivate/action`, `jobs/read`, `jobs/write`, `jobs/delete`, `jobs/start/action` |
| `Microsoft.DBforPostgreSQL`   | `flexibleServers/read`, `flexibleServers/write`, `flexibleServers/start/action`, `flexibleServers/stop/action`, `flexibleServers/firewallRules/write`                                                                                                                                   |

`roleAssignments/write` is the broadest of these: it is what lets the driver give the pull identity AcrPull on the
registry. A customer who will not grant it can make the identity and the role assignment themselves and the driver's
conflict handling treats an existing assignment as made. The built-in Contributor role does not hold it (its `notActions`
exclude `Microsoft.Authorization/*/Write`), and `VerifyAccess` names it, with the registry data actions, as missing. A
grant of every action (`*`, Owner) is accepted and reported as extra.

A role change can take up to 10 minutes to take effect (the RBAC troubleshooting page), so a `VerifyAccess` run straight after a role change can
name an action as missing that is about to arrive.

## The customer's standing monthly cost

With nothing running, the customer pays only for what does not scale to zero: about **23.98 US dollars a month**
(`azure.StandingMonthly()`), a dated estimate from West Europe list prices read from the Azure Retail Prices API on 28
November 2026.

| Item                                                | Price read 28 November 2026 | A month                 |
| --------------------------------------------------- | --------------------------- | ----------------------- |
| PostgreSQL Flexible Server Burstable B1ms compute   | 0.0199 USD an hour          | 14.53 USD (730 hours)   |
| PostgreSQL Flexible Server storage, 32 GB           | 0.1369 USD per GB a month   | 4.38 USD                |
| Container Registry Basic                            | 0.1666 USD a day            | 5.07 USD (30.4167 days) |
| Container Apps environment, app and jobs while idle | no standing charge          | 0 USD                   |

The app bills per second only while a replica runs: vCPU 0.000034 USD a second active and 0.000004 idle, memory 0.000004
USD per GiB-second, requests 0.56 USD per million, after a monthly free grant of 180,000 vCPU-seconds, 360,000
GiB-seconds and 2 million requests. The due job runs every minute for a few seconds, which the free grant covers. An
`EstimateCost` adds the scaling the customer asked for (warm replicas) and an assumed 100,000 requests of 2 seconds each
to the standing cost, and its basis says so. Data transfer, Log Analytics and extra database storage are not included.
Prices change; the table is in `runtime/internal/drivers/azure/estimate.go` and is dated, never fetched.

## Differences from the AWS driver

- The request ceiling is 240 seconds, not 15 minutes, so long runs go through jobs (OQ-O (c)).
- PostgreSQL has no automatic pause or resume. `Wake` and `Sleep` exist but are never automatic.
- There is no one-shot timer, so wakes are held wakes and one repeating job fires them.
- The standing cost is 23.98 US dollars a month, where AWS has none while idle.
- Secrets are Container Apps secrets, not a secret manager, and are write-only.

## Open items for a live account

These were not confirmed on a Microsoft page on 28 November 2026. Each is a place where a live Azure test could
differ from the fake.

- `If-Match` on a Container Apps update answers 412 on a stale tag (the page lists no etag).
- `GET /subscriptions/{id}/providers/Microsoft.Authorization/permissions`: only the resource group scope has a page; the
  driver reads the subscription scope, because the resource group may not exist before `CreateLocation`.
- The Container Registry create call and its API version `2025-04-01`: no REST page was found, only the template reference
  that lists the version.
- The `/oauth2/exchange` and `/oauth2/token` calls are documented by the Azure registry project, not Microsoft Learn.
- A run-job start with a container override carries the environment (the driver sends the whole container so nothing is
  lost), and a merge patch of a job keeps its secrets.
- Server-sent events through the ingress, the PostgreSQL start time, the job start time, and the wake delay of the due job.
- The job command (`/var/task/bootstrap` with the guard's arguments) and the settings `BAORI_DATABASE_URL` and
  `BAORI_STORE_MAX_OPEN_CONNS` are read by the guard (W10G), proven only against fakes; a live run is still open.

## Sources

Every page below was read on 28 November 2026. The date is also in the comment of each fake handler that follows it.

- Container Apps, Create or Update, api-version 2026-07-01, `Azure-AsyncOperation` and `Retry-After`: <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/container-apps/create-or-update> (read 28 November 2026)
- Container Apps, Update (PATCH): <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/container-apps/update> (read 28 November 2026)
- Container Apps revisions, List and Deactivate: <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/container-apps-revisions/list-revisions> and <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/container-apps-revisions/deactivate-revision> (read 28 November 2026)
- Container Apps jobs, Create or Update, Update and Start: <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/jobs/create-or-update> and <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/jobs/start> (read 28 November 2026)
- Managed environments, Create or Update: <https://learn.microsoft.com/en-us/rest/api/resource-manager/containerapps/managed-environments/create-or-update> (read 28 November 2026)
- Container Apps ingress, 240 second request timeout, WebSocket, gRPC: <https://learn.microsoft.com/en-us/azure/container-apps/ingress-overview> (read 28 November 2026)
- Container Apps jobs, cron in UTC, `replicaTimeout`: <https://learn.microsoft.com/en-us/azure/container-apps/jobs> (read 28 November 2026)
- Container Apps billing, free grant, idle rates: <https://learn.microsoft.com/en-us/azure/container-apps/billing> (read 28 November 2026)
- Container Apps revisions and traffic: <https://learn.microsoft.com/en-us/azure/container-apps/revisions> (read 28 November 2026)
- Pull an image with a managed identity, the AcrPull role id: <https://learn.microsoft.com/en-us/azure/container-apps/managed-identity-image-pull> (read 28 November 2026)
- Permissions, List For Resource Group, api-version 2022-04-01: <https://learn.microsoft.com/en-us/rest/api/authorization/permissions/list-for-resource-group> (read 28 November 2026)
- Role Assignments, Create, api-version 2022-04-01: <https://learn.microsoft.com/en-us/rest/api/authorization/role-assignments/create> (read 28 November 2026)
- User Assigned Identities, Create Or Update, api-version 2024-11-30: <https://learn.microsoft.com/en-us/rest/api/managedidentity/user-assigned-identities/create-or-update> (read 28 November 2026)
- Resource groups, Create Or Update, api-version 2021-04-01: <https://learn.microsoft.com/en-us/rest/api/resources/resource-groups/create-or-update> (read 28 November 2026)
- Resources, List By Resource Group, tag filter drops tags: <https://learn.microsoft.com/en-us/rest/api/resources/resources/list-by-resource-group> (read 28 November 2026)
- PostgreSQL Servers, Stop and Start, api-version 2026-10-01, and Create, api-version 2024-08-01: <https://learn.microsoft.com/en-us/rest/api/postgresql/servers/stop>, <https://learn.microsoft.com/en-us/rest/api/postgresql/servers/start> and <https://learn.microsoft.com/en-us/rest/api/postgresql/servers/create> (read 28 November 2026)
- PostgreSQL Flexible Server limits, B1ms 50 connections, restart after seven days stopped: <https://learn.microsoft.com/en-us/azure/postgresql/flexible-server/concepts-limits> (read 28 November 2026)
- PostgreSQL Flexible Server public access and the Azure services rule: <https://learn.microsoft.com/en-us/azure/postgresql/flexible-server/concepts-networking-public> (read 28 November 2026)
- Start compute of a server, `ServerIsNotStopped`, capacity not guaranteed: <https://learn.microsoft.com/en-us/azure/postgresql/flexible-server/how-to-stop-start-server-portal> (read 28 November 2026)
- Container Registry authentication, tokens and the fixed user name: <https://learn.microsoft.com/en-us/azure/container-registry/container-registry-authentication> (read 28 November 2026)
- Container Registry SKUs: <https://learn.microsoft.com/en-us/azure/container-registry/container-registry-skus> (read 28 November 2026)
- Container Registry resource template reference, api-version list: <https://learn.microsoft.com/en-us/azure/templates/microsoft.containerregistry/registries> (read 28 November 2026)
- Registry token exchange, `POST /oauth2/exchange` and `/oauth2/token`: <https://github.com/Azure/acr/blob/main/docs/AAD-OAuth.md> (read 28 November 2026)
- RBAC troubleshooting, up to 10 minutes for a role change: <https://learn.microsoft.com/en-us/azure/role-based-access-control/troubleshooting> (read 28 November 2026)
- Azure Retail Prices API: <https://learn.microsoft.com/en-us/rest/api/cost-management/retail-prices/azure-retail-prices> and <https://prices.azure.com/api/retail/prices> (read 28 November 2026)
