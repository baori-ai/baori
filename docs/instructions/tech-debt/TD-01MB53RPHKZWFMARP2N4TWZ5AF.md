---
id: "TD-01MB53RPHKZWFMARP2N4TWZ5AF"
title: "A deploy that races a removal at a location gate can leave a function the gate does not know"
kind: "bug"
severity: "low"
status: "open"
files:
  - "runtime/internal/egret/location/deploy.go"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T03:54:42.551Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The deploy and attach routes of a location gate hold only their own `serial` lock (`runtime/internal/egret/location/deploy.go`, `Run`). A deploy that races `running.remove` of the same environment can make the function again after the removal dropped the attachment. A function then runs that the gate no longer knows.

Found by reading in the early review of the gate (minor 6, FR-34). Not run.

## Why it is not fixed now

Taking the environment's operations lock in both routes is the plain fix, and it is wrong: an emergency stop waits for that lock, and a deploy may take minutes, while the ruling says a stop waits at most 60 seconds. It needs a second lock that removal, deploy and attach share and a stop never takes, held by one object the three handlers are given. That touches how the connector wires its routes. The race needs a person to remove and another to deploy the same environment in the same minute, and the driver finds the function by its tags, so `baori deploy --remove` still takes it away.

## Fix

One lock for each environment, made in the connector's wiring, that `running.remove`, the deploy route and the attach route take before they read the attachment. Test: a deploy that hangs while a removal is asked.
