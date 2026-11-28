---
id: "TD-01M8E6ZMG7K7PPE0Q7CZH41XE7"
title: "release --ci desired state is still signed with the stored test key"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/release/ci/release-ci.ts"
found_in:
  change: "01M8DZFD8RPKMQGFRDA1JAXWTV"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "d6cd7b21-78d2-4755-b62d-c4cfa48d91a6"
created_at: "2026-11-27T09:57:00.002Z"
reopened_at: null
issue: null
closed_reason: "release --ci signs the desired state to a connected server keyless or stops; release-ci.test.ts AC-21 and AC-22 prove it never uses the stored test key."
---

## What

baori release --ci signs the release keyless, but the desired state sent to the server is still signed with the stored test key. That is acceptable for test environments (CI never reaches production: release-ci-production) but means the desired state is not tied to the CI identity. Needed: sign the desired state keyless too, or have the server accept a keyless desired state from a pinned CI identity.

## Closed (change 01M8GHKMM2QRQEVQD6NTV1MG49)

The desired state sent to a connected server is signed by the same keyless session as the release, and never by the stored test key: `packages/baori/src/release/ci/release-ci.ts` says so in its header, and `packages/baori/test/release-ci.test.ts` proves it with `AC-22` (no keyless identity stops with `ci_identity_missing`, nothing signed, nothing sent) and `AC-21` (a Sigstore outage never falls back to the stored test key).
