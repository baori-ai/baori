---
id: "TD-01M9A8CCABH6GVK1CDK958TQKZ"
title: "npm-release holds the hand-released signer (0.1.0) to every chain v-tag, so a chain release tag is refused"
kind: "bug"
severity: "medium"
status: "open"
files:
  - "packages/signer/package.json"
  - "scripts/npm-release.mjs"
found_in:
  change: "01M9A721SEN6ABMQN9MXP6G845"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "b7510934-bbe0-4ff0-b419-7afc80abd949"
created_at: "2026-12-08T07:20:10.271Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

scripts/npm-release.mjs (refusePackages, fed by readPackages in scripts/npm-release/order.mjs) holds every public
package under packages/ to the v-tag version, but packages/signer is outside the paqad chain (released by hand) and
sits at 0.1.0 while the chain moves baori, brain and the connectors to the plan version (0.1.1 today). So any v-tag the
chain produces makes npm-release --verified refuse with "the tag ... does not match the version of @baori/signer@0.1.0".

Found in review of change 01M9A721SEN6ABMQN9MXP6G845; pre-existing and outside its spec (FR-9 keeps signer unchanged;
non-goal: changing packages/signer or its hand release).

## Fix

Decide how a hand-released package meets the npm-release equal-version rule: leave it out of the v-tag publish (own
tag and publish path, like the held pin-path list) or add it to the chain bump. Add a guard test that a chain bump
followed by refusePackages for the new v-tag passes over the real package tree.
