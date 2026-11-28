---
id: "TD-01M7NE1A7PSNM8FAFVSKRX0P5G"
title: "Callbacks that deliver a run's output to an address the caller names"
kind: "follow-up"
severity: "medium"
status: "closed"
files:
  - "runtime/internal/entrywait/entrywait.go"
  - "runtime/internal/delivery/outbox.go"
  - "runtime/internal/delivery/handler.go"
  - "runtime/internal/delivery/send.go"
found_in:
  change: "01M7MPMBCM2785WXAR4ZGSHGY9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T18:59:14.261Z"
reopened_at: null
issue: null
closed_reason: "Built in change 01M8H38H04P9R43F3F1S7BHCNW: owner-declared deliveries picked by Baori-Deliver-To, signed with HMAC-SHA256 and a stable delivery id, sent from an outbox on the run record with six bounded attempts; AC-14 to AC-26 prove it."
---

## What

A caller of a way in may now wait for its run's output with `Prefer: wait=<seconds>`, up to the guard's cap of at most 60 seconds (TD-01M75WA7RBS44WP8S8SNSXDWXY, AC-36 to AC-38). A run that takes longer, such as one waiting on an approval, still answers `202` with the run id, and the caller reads the output later through `GET /api/runs/<id>` with the same key. No callback to an address the caller names is built.

## Rating

Follow-up (feature), filed once by ruling at the spec freeze of change 01M7MPMBCM2785WXAR4ZGSHGY9, which names callbacks as follow-up work. A callback needs its own decisions: who may name an address, how the guard signs the call, and how it retries.

## Stays open with the ruled design (change 01M8GHKMM2QRQEVQD6NTV1MG49)

The callbacks follow-up was filed at decisions:1777 of `docs/decisions-during-build.md`. It is not built in this change; `runtime/internal/entrywait/entrywait.go` is unchanged. The design the chief ruled, to build later as one change:

- **Who names an address.** Only the project owner. Addresses are declared by the owner in project configuration, each with a name, and a caller picks one by name. A caller never sends a free address.
- **Scheme.** `https` only. A plain `http` address is refused when the owner declares it.
- **Refused addresses.** Private, loopback, link-local and cloud metadata addresses (for example `169.254.169.254`) are refused, checked on the address the name resolves to at send time, not only when declared.
- **No redirects.** The guard follows none, so a good address cannot send the output on to a bad one.
- **Signing.** Each address has its own secret. The guard signs the body with HMAC-SHA256 under that secret, sends the signature and a timestamp, and the receiver rejects a call older than a 5-minute replay window.
- **Delivery id.** Every delivery carries an id that stays the same across retries, so the receiver can drop a repeat.
- **Durable outbox.** After the run ends, the output goes into a durable outbox record and is sent from there, so a guard restart loses nothing.
- **Bounded retries.** A failed send is retried a bounded number of times with growing waits. When the last try fails, the failure is recorded on the run, in plain words, with the address name (never the secret).
- **What stays.** A caller that gets `202` after `Prefer: wait` still reads the output later with `GET /api/runs/<id>` and the same key. Polling is not replaced.

## Closed (change 01M8H38H04P9R43F3F1S7BHCNW)

Built as ruled, in `runtime/internal/delivery` and the guard's http and `POST /api/runs` routes:

- The owner declares `deliveries: { <name>: { url, secret } }`; a caller picks one with `Baori-Deliver-To: <name>`, matched exactly after the route's key check. Any other value, an empty one, two values or a url is refused 400 before a run is made, and the sentence names no address.
- Each attempt is an https POST through the fenced transport: no proxy from the environment, the resolved address checked at send time (private, loopback, link-local, CGNAT, unspecified, IPv6 ULA and link-local, IPv4-mapped forms and the metadata addresses refused) and no redirect followed.
- Headers `Baori-Delivery` (the same on every attempt, from the run id and the address name), `Baori-Timestamp` and `Baori-Signature`, signed afresh on every attempt; receivers check the 5-minute window and dedupe on the delivery id (at least once).
- The body is version 1 with the run id, status, endedAt and output; an output over 256 KiB is left out and the body points to `GET /api/runs/<id>`.
- The outbox is `Run.Delivery`: the update that ends a run arms `deliver-<run>-1` and writes the delivery pending; the wake handler is idempotent under a store lease and re-reads the declaration at send time. Six attempts: at run end, then after 1m, 5m, 30m, 2h and 12h, each a one-time schedule that deletes itself. 2xx is delivered; 408, 429, 5xx, timeout, TLS and network errors retry; 3xx, other 4xx, a refused address or a removed declaration stop. The last failure names the address and a fixed failure class, never the secret, url, IP or receiver text.
- Polling `GET /api/runs/<id>` is unchanged and now shows the delivery state and last failure.

Left as tech debt by ruling: an owner resend route, dual signing during secret rotation, an inline first send, and delivery for MCP callers and scheduled or wake-started runs.
