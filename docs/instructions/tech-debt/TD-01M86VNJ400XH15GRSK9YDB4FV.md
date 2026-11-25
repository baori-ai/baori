---
id: "TD-01M86VNJ400XH15GRSK9YDB4FV"
title: "Lambda bootstrap does not answer API Gateway WebSocket route events"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "docker/runtime/bootstrap.go"
  - "runtime/internal/drivers/aws/sandbox/websocket_test.go"
found_in:
  change: "01M86T77Y4GVG6RBJD4GCV7DH5"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "baed5382-d0c8-4c1b-8017-bf4144be0241"
created_at: "2026-11-24T13:24:34.206Z"
reopened_at: null
issue: null
closed_reason: "lambdart answers the WebSocket route events: $connect 200, $default posted to the broadcaster's message route with the connection id from requestContext, $disconnect 200 (fix 2 of fix/real-aws-sandbox-faults)"
---

## What

The runtime image's Lambda bootstrap (`docker/runtime/bootstrap.go`) answers every invocation with the same JSON body,
`{"guard":...,"worker":...,"answered":true}`, with no `statusCode`, and never hands an API Gateway WebSocket event
(`$connect`, `$disconnect`, `$default`) to the guard. The broadcaster's `Messages` handler in
`runtime/internal/drivers/aws/broadcast` expects the integration to post each route message to the guard with the
connection id in `X-Baori-Connection-Id`, which nothing does today.

Real API Gateway may refuse `$connect` for an answer without a 2xx `statusCode`. If it does, `TestSandboxWebSocketLimits`
fails at its first dial naming the status, before it measures anything, so A4 cannot be measured until the bootstrap
answers `$connect` with 200. Floci accepted the connection, so only a real-AWS run can say.

Fix when A4 is first run: route API Gateway WebSocket events from the bootstrap to the guard (connect: 200; default:
post the body to `/api/streams/websocket/messages` with the connection id; disconnect: forget), with a test.

## Confirmed on real AWS, 24 November 2026

`TestSandboxWebSocketLimits`, run as `sandbox-deployer` in eu-west-3 against `main` at 837aab3f, failed at its first
dial: API Gateway answered the WebSocket upgrade with 502. The gap is real, so the broadcaster cannot accept a client on
AWS. The Lambda entry point is now `runtime/internal/drivers/aws/lambdart` (pull request 69 replaced
`docker/runtime/bootstrap.go`); the fix belongs there, and A4 can be measured once `$connect` is answered with 200.
