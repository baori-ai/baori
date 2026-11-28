---
id: "TD-01M88GCXZ9Q57DQG6J1SAF66VR"
title: "Scheduler wakes on Lambda always fail: the image's guard runs on --store memory, which guard wake refuses"
kind: "gap"
severity: "high"
status: "open"
files:
  - "runtime/cmd/bootstrap/boot.go"
  - "runtime/cmd/guard/wake.go"
found_in:
  change: "01M87JPD1XPW3XQZ3RT7FQ6ABT"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "88a343cb-466c-464b-b22e-d41e674620e6"
created_at: "2026-11-25T04:46:06.174Z"
reopened_at: null
issue: null
closed_reason: null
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
