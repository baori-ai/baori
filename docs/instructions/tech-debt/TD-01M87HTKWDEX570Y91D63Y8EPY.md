---
id: "TD-01M87HTKWDEX570Y91D63Y8EPY"
title: "The front door, WebSocket API and wakes never reach the guard on Lambda"
kind: "gap"
severity: "high"
status: "closed"
files:
  - "runtime/internal/drivers/aws/lambdart/lambdart.go"
found_in:
  change: null
  issue: null
  stage: null
found_by: "orchestrator"
session: "56293b89-2446-4c00-8fb2-d8013d46aa72"
created_at: "2026-11-24T19:51:48.828Z"
reopened_at: null
issue: null
closed_reason: "lambdart now routes the front door to the guard, answers the WebSocket route events and hands scheduler wakes to guard wake; unknown events get Baori.UnknownEvent (fixes 1 to 3 of fix/real-aws-sandbox-faults)"
---

## What

## What

On real AWS (24 November 2026, eu-west-3, `main` at 837aab3f) a deployed environment's API Gateway HTTP front door
never reaches the guard. Every request, whatever its method and path, is answered 200 with the image's fixed body
`{"guard":"started","worker":"started","node":"v18.20.8","answered":true}`. That includes `POST /api/runs` with no
key, which the guard would refuse with 401, and paths the guard does not have.

The cause is `runtime/internal/drivers/aws/lambdart`: it proxies an invocation to the guard only when
`event.functionAddress()` holds (payload 2.0 from a `lambda-url` domain with an IAM caller). The front door sends
payload 2.0 from its own `execute-api` domain, so it gets the fixed answer, as do the WebSocket API
(TD-01M86VNJ400XH15GRSK9YDB4FV) and the scheduler's wakes. `docs/drivers/aws.md` says so in one sentence, but no item
tracked it.

So on AWS a deployed app serves no API through its public address, accepts no WebSocket client and runs nothing when a
wake fires: A7's lateness numbers time Lambda's START line, not a wake doing its work. A client is also told 200 for a
run that was never started.

## Fix

Route every invocation the driver wires up to the guard: the front door's payload 2.0 events as requests on the
loopback (answering with the guard's status, headers and body), WebSocket route events as TD-01M86VNJ400XH15GRSK9YDB4FV
describes, and a wake's event to the guard's wake handler. Answer any other event with an error rather than 200. Prove
each on real AWS with a sandbox test that calls the front door and checks a guard answer, such as 401 without a key.
