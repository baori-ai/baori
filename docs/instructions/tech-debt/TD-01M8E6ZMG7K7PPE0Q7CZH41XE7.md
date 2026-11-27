---
id: "TD-01M8E6ZMG7K7PPE0Q7CZH41XE7"
title: "release --ci desired state is still signed with the stored test key"
kind: "gap"
severity: "low"
status: "open"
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
closed_reason: null
---

## What

baori release --ci signs the release keyless, but the desired state sent to the server is still signed with the stored test key. That is acceptable for test environments (CI never reaches production: release-ci-production) but means the desired state is not tied to the CI identity. Needed: sign the desired state keyless too, or have the server accept a keyless desired state from a pinned CI identity.
