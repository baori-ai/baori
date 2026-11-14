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
- A repeat with the same key and the same body answers `202` with the same run id and `Idempotent-Replayed: true`. No second run starts.
- The same key with a different body is refused with `422`: `This Idempotency-Key was already used for a different request. Send a new key for a new request.`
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

The records live in the guard's store, so they survive a restart, and guards that share one Postgres store share them: when two guards get the same key at once, one claims it and starts the run, and the other answers `409` until the first run has started, then `202` with its run id. A start that fails lets the claim go at once, but a guard that dies between the claim and the start leaves the claim pending, so the key answers `409` until its window ends (72 hours by default); TD-01M7CQJ7W62WSZNTAZP6HXZ1CK tracks giving a claim a short lease. When the store does not answer, the guard answers `503` with a plain reason and starts nothing; the caller may send again. A guard on `--store memory` has no durable store: it keeps up to 100,000 records in its own memory, the oldest forgotten first, forgets them on restart, shares them with no other guard, and says so in one warning at start.
