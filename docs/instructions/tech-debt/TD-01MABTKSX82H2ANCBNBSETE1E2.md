---
id: "TD-01MABTKSX82H2ANCBNBSETE1E2"
title: "The shipped guard and deploy program have no signature of our own, to settle before 1.0.0"
kind: "gap"
severity: "high"
status: "open"
files:
  - ".github/workflows/npm-release.yml"
  - "scripts/runtime-binaries.mjs"
found_in:
  change: "01MABJ7D9PDBRCZ313HMTZZXD8"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "d486dc60-e860-4670-bd9e-b315c13e8353"
created_at: "2026-12-21T08:13:44.120Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

Every Baori npm package has npm provenance, and `baori` checks the sha256 of the guard and the deploy program before each start. There is no signature of our own on the two programs, and the macOS files carry only the ad-hoc signature that Go writes. Requirements sections 10 and 11 ask for a signature and an SBOM.

The SBOM is done. `scripts/runtime-sbom.mjs` makes a CycloneDX 1.6 list of each program from the build information inside it, with its sha256 and no time. The list is in the runtime package of its platform (`guard.cdx.json`, `deploy.cdx.json`), `release-notes.yml` puts it on the GitHub release, and a release refuses a program without its own list. `test/runtime-sbom.test.ts` proves it.

The presence helpers have a signature too: `presence-helpers.yml` publishes no file without the signature of Apple's notary or of a named signer. The guard and the deploy program do not.

## Fix, to settle before 1.0.0

Sign the programs with the release keys, and rule on notarization for macOS.
