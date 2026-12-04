# Repeated calls: one run per request

A caller that times out cannot tell whether its call landed. If it sends again, a refund could run twice. Baori lets the caller name the request, so a repeat answers the run the first call started.

## Naming a request

Send an `Idempotency-Key` header on an http route:

```sh
curl -X POST http://127.0.0.1:4317/support/refunds \
  -H 'content-type: application/json' -H 'authorization: Bearer <your key>' \
  -H 'idempotency-key: refund-A-1001-1' \
  -d '{"id":"T-1","subject":"Refund","body":"Torn","orderId":"A-1001","customerId":"C-7"}'
```

- The first call starts the run and answers `202` with `{"runId": ...}`.
- A repeat with the same key, the same body and the same `Baori-Deliver-To` address (or none) answers `202` with the same run id and `Idempotent-Replayed: true`. No second run starts.
- The same key with a different body, or with the same body and another `Baori-Deliver-To` address (or one added or left out), is refused with `422`: `This Idempotency-Key was already used for a different request. Send a new key for a new request.` The delivery address is part of the request, so a retry never sends the result somewhere the first call did not name. Proven by `TestAC1003TheSameIdempotencyKeyAndBodyToAnotherDeliveryAddressIs422` in `runtime/internal/server/deliver_to_test.go`.
- A call with no header behaves as before: each one starts a run.

Parallel calls with one key wait only until the first has its run id, then all answer it; calls with other keys never wait on them. Proven by `TestAC7AC9FiftyParallelPostsWithOneIdempotencyKeyGetOneRun` in `runtime/internal/server/webhook_test.go`.

A key belongs to the caller's key and the route: the same text from another caller or on another route is its own request. Webhooks use the sender's delivery id the same way; see [Webhooks](../webhooks/README.md). MCP calls take no key.

## How long a key is remembered

3 days by default, which outlasts Stripe's retries. A way in may set its own window:

```ts
entry.http('/refunds', Refund).repeatWindow('12 hours')
```

After the window, the same key starts a new run. A window shorter than a sender's retry period lets a late retry start a second run. A start that fails saves nothing, so a retry starts fresh.

## Known limits

The records live in the guard's store, so they survive a restart, and guards that share one Postgres store share them: when two guards get the same key at once, one claims it and starts the run, and the other answers `409` until the first run has started, then `202` with its run id. A start that fails lets the claim go at once. A pending claim holds its key for a lease of 30 seconds, and the record that names the started run replaces it for the whole window. A guard that dies between the claim and the start, or whose record of the started run is not kept, leaves the claim pending: the key answers `409` until the lease has passed, and the next call with it then takes the claim over and starts the run. A start that takes longer than the lease can be taken over by a second call, so the lease is far above the time a start takes (`TestTD01M7CQJ7W62AC17CrashedPendingClaimTakenOverAfterLease` in `runtime/internal/door/lease_test.go`, and check 26 of the store suite on every store, Postgres included). A claim's lease is its owner token: the guard that claimed keeps its run in the record, or lets the claim go after a failed start, only while the record is still its own pending claim, in one compare-and-set on the store. So a slow start whose claim another guard took over never overwrites or deletes that guard's claim or record: later calls replay the run of the guard that holds the key, and the slow guard answers its own run and logs that its repeat record was not kept. Its run has started by then and is not undone (`TestTD01M7CQJ7W62AC17AStartSlowerThanTheLeaseNeverOverwritesTheClaimThatTookItOver` and `TestTD01M7CQJ7W62AC12AFailedStartSlowerThanTheLeaseNeverLetsGoTheClaimThatTookItOver` in `runtime/internal/door/takeover_test.go` on the embedded store, and check 27 of the store suite on every store). When the store does not answer, the guard answers `503` with a plain reason and starts nothing; the caller may send again. A guard on `--store memory` has no durable store: it keeps up to 100,000 records in its own memory, the oldest forgotten first, forgets them on restart, shares them with no other guard, and says so in one warning at start.
