---
id: "TD-01MABTKSX82H2ANCBNBSETE1E2"
title: "The shipped guard and deploy program have no signature of our own and no SBOM, to settle before 1.0.0"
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

Every Baori npm package has npm provenance, and `baori` checks the sha256 of the guard and the deploy program before each start. There is no signature of our own on the two programs and no SBOM of what is compiled into them. Requirements sections 10 and 11 ask for both. The macOS files carry only the ad-hoc signature that Go writes.

The presence helpers do have both: `presence-helpers.yml` signs the Linux programs as the workflow of `main` and publishes no file without a right signature, and `scripts/presence-helper.mjs sbom <program>` prints a CycloneDX list of what is compiled into any Go program. The guard and the deploy program do not use them yet.

## Fix, to settle before 1.0.0

Make an SBOM of each program, with `sbomOf` of `scripts/presence/sbom.mjs`, in the `runtime-binaries` job of `.github/workflows/npm-release.yml`, sign the programs with the release keys, and rule on notarization for macOS.
