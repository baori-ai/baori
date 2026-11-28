---
id: "TD-01M7NE1A7PSNM8FAFVSKRX0P5G"
title: "Callbacks that deliver a run's output to an address the caller names"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "runtime/internal/entrywait/entrywait.go"
found_in:
  change: "01M7MPMBCM2785WXAR4ZGSHGY9"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "54fd3b33-3a71-4d54-8c2f-a2d80a89245e"
created_at: "2026-11-17T18:59:14.261Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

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
