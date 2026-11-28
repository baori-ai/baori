---
id: "TD-01M88GCXZ9Q57DQG6J1SAF66VR"
title: "Scheduler wakes on Lambda always fail: the image's guard runs on --store memory, which guard wake refuses"
kind: "gap"
severity: "high"
status: "closed"
files:
  - "runtime/cmd/bootstrap/boot.go"
  - "runtime/cmd/guard/wake.go"
  - "runtime/cmd/deploy/act.go"
  - "runtime/cmd/deploy/aws_wake_dockerproofs_test.go"
found_in:
  change: "01M87JPD1XPW3XQZ3RT7FQ6ABT"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "88a343cb-466c-464b-b22e-d41e674620e6"
created_at: "2026-11-25T04:46:06.174Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8H38H04P9R43F3F1S7BHCNW: the Docker run of TestAC11AScheduledWakeOnTheAgentImageIsHandledOnceOnTheDataAPIStore passed on 28 November 2026. deploy --target aws pushes the agent image FROM the pinned runtime and deploys it by digest; floci's EventBridge Scheduler fired the route wake the guard armed, and that wake delivered twice gave one run record on the Data API store and one claim on the front desk. The second delivery was emulated with the pinned scheduler event; the first was floci's own firing. Reopen if that run fails."
---

## What

The Lambda image's bootstrap starts the guard with `serve --store memory` (runtime/cmd/bootstrap/boot.go guardArgs), and
wakeArgs copies that store flag into `guard wake`. `guard wake` always runs under `--wakes eventbridge`
(runtime/cmd/guard/wake.go runWake), and checkWakesStore refuses `--wakes eventbridge` on `--store memory`. So on
today's image every scheduler wake fails as Baori.WakeFailed, the scheduler retries until its policy runs out, and no
scheduled work runs from a wake. The lambdart routing (fix 3 of fix/real-aws-sandbox-faults) is real; the guard end is
not reachable until the image's guard runs on a durable store it shares with serve (the Data API store) and serve arms
wakes under `--wakes eventbridge`. docs/drivers/aws.md says so; AC-23 is met only against a fake WakeFunc.

Done: the Lambda image picks the declared Postgres/Data API store for serve and wake, and an awssandbox test fires one
real EventBridge wake and sees its work run once.

## Progress (change 01M8GHKMM2QRQEVQD6NTV1MG49, slice B)

Bootstrap now reads the compiled store choice the image carries at /var/task/store.json (with /var/task/connections.json)
and gives serve and guard wake the same store flags: `--store-config` and `--connections` naming those files, the local
store file under /tmp/baori, and `--wakes eventbridge` when the driver set BAORI_WAKES_GROUP
(TestAC7GuardAndWakeArgsCarryTheDeclaredStore). With no store choice in the image it keeps `--store memory`, logs one
line naming the fix, and arms nothing outside. `deploy --target aws` refuses, before it reaches AWS, a project whose
config/store.ts does not name a dataapi connection (TestAC8LambdaWithoutDurableStoreIsRefusedAtDeploy).

Still open until proven: the agent image must copy .baori/store.json and .baori/connections.json into /var/task, and
the Docker wake scenario (AC-9) must see one scheduled wake handled on the Data API store. Close this entry then.

## Progress (change 01M8GHKMM2QRQEVQD6NTV1MG49, integration)

The agent image built by `baori build --image` now carries the store choice: `COPY .baori/store.json` and
`COPY .baori/connections.json` into /var/task when the project declares a store (build-image.ts, dockerfile.ts).

Still open, and this is the one step left: `deploy --target aws` installs the Baori-pinned runtime image (act.go
`install`, targets.go `awsTarget`, setup.go CreateFunction with `cfg.BaseImage`), which holds no project files, so on a
real AWS deploy the store choice still reaches no Lambda. Closing this needs the deploy flow to build the project's
agent image FROM the pinned runtime digest, push it to the customer's ECR repository, sign it with the customer's key
(driver.Deploy checks the image signature against `cfg.Key`) and deploy that digest, with the pin match check in act.go
widened to the agent image's repository; then the AC-9 Docker wake scenario. Severity stays high.

## Closed (change 01M8H38H04P9R43F3F1S7BHCNW, A-PROOF)

The step left open above is built: `deploy --target aws --push` proves the agent image is FROM the pinned runtime by
layer prefix and pushes it, and `--image` deploys the customer-signed digest, so the function holds the project's
store.json and connections.json from CreateFunction on (A-GO, A-TS). AC-9 of change 01M8GHKMM2QRQEVQD6NTV1MG49 became
AC-11 here.

The proof, `TestAC11AScheduledWakeOnTheAgentImageIsHandledOnceOnTheDataAPIStore` in
runtime/cmd/deploy/aws_wake_dockerproofs_test.go (dockerproofs tag), builds an agent image FROM the local runtime
image digest, pushes it to the compose image-registry with the deploy command, deploys it through the AWS driver on
the floci aws-emulator, and runs its guard on the Data API store (local-data-api, a database of its own). The guard
arms its route wake in floci's EventBridge Scheduler. It then reads the store: one claim and one run record.

Which half is emulated (FLOCI-HONESTY):

- The second delivery is always emulated: floci delivers each firing once, so the proof invokes the function with the
  scheduler's exact event shape (pinned once in the test, from the AWS Scheduler context attributes page read on
  2026-11-28) for the same scheduled time, and the guard answers it as a duplicate.
- The first delivery is floci's own firing when floci fires the schedule the guard armed and the guard claims it within
  two cadences; otherwise floci did not fire it in a form the guard handles, and the first delivery is emulated too.
  The run's log line `AC-11 first delivery: ...` says which it was.
- The registry token: floci answers ECR GetAuthorizationToken, or a stand-in inside the test file answers it, logged as
  `AC-11 registry token: ...`.
- The guard's one AWS endpoint inside the Lambda container is a compose router (aws-router in docker/compose.aws.yaml)
  that sends rds-data calls to local-data-api and the rest to floci. It is test wiring: no emulator host is in runtime
  code (RL-a3f1).

- The guard's endpoint is plain http on a loopback address: the proof's agent image starts a node TCP forwarder on
  127.0.0.1:4566 to aws-router before /lambda-entrypoint.sh, since the wakes driver rightly takes plain http only on a
  loopback host. The runtime image, bootstrap and guard run unchanged. Test wiring only.
- Where the proof reads: runs from the Data API database, and the claim from the environment's front desk, the
  DynamoDB table `<environment>-desk` on floci (pk `wake-claim:<tenant>`, sk `wake`, a NUL and `<route>@<at>`).

Result of the Docker run on 28 November 2026 (passed in 68 s of test time):

```
AC-11 registry token: floci answered GetAuthorizationToken
AC-11 first delivery: floci's scheduler fired the schedule the guard armed; second delivery: emulated with the pinned scheduler event
```

floci fired the route wake at 16:10:00Z; the guard logged `outcome=started`, then `outcome=duplicate` for the
emulated second delivery. The store held one claim `route-97ea29b510f68e4918e09b05@2026-11-28T16:10:00Z` and one run.

A real EventBridge Scheduler firing on real AWS stays with the aws-sandbox suite.
