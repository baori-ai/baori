---
id: "TD-01M8H7NGV506MADEWCM1H5YK6H"
title: "Delivery secret rotation signs with one secret; dual signing during a switch is not built"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/delivery/send.go"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T14:06:40.447Z"
reopened_at: null
issue: null
closed_reason: "Closed by change 01M8HT3D7RWRDKE506V8H6E9JV. An address may name previousSecret and previousUntil (runtime/internal/entries/entries.go, Delivery.Rotating); while previousUntil is after now and at most 30 days ahead, each attempt carries one Baori-Signature header with the signatures under the current and the previous secret joined by a comma (runtime/internal/delivery/send.go, signing.SignBoth), else the single signature byte for byte. Both secrets are read by name at send time and never logged or stored on the run. Tests: TestAC17*, TestAC18*, TestAC19* in runtime/internal/delivery, runtime/internal/signing/delivery_both_test.go, runtime/internal/entries/deliveries_rotation_test.go, and test/delivery-followups-go-acceptance.test.ts."
---

## What

Change 01M8H38H04P9R43F3F1S7BHCNW (chief ruling SECRET-ROTATION, 28 November 2026) gives each delivery address one
secret, read by name at send time. While an owner rotates it, the receiver must accept the old and the new secret
during its switch; Baori signs each attempt with the current secret only.

## Fix

Let an address name a second, older secret for a bounded window and send `Baori-Signature` under both, so a receiver
can switch without a gap. Keep every secret read by name, never logged or stored on the run.
