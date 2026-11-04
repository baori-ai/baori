---
id: "TD-01M6KBVMZ282BR942DHTD9TP2N"
title: "The freeze's spec review calls every FR, NFR and AC id in a pipeline spec a dangling reference"
kind: "bug"
severity: "low"
status: "open"
files:
  - ".paqad/ledger/feature-evidence/guard-checks-what-it-loads-01M6K6D6H9B7D6HW3JH5ZRXY5A/spec.md"
found_in:
  change: "01M6K6D6H9B7D6HW3JH5ZRXY5A"
  issue: null
  stage: "review"
found_by: "review"
session: "b4bd0dcb-8d47-4b58-905c-271b5460c017"
created_at: "2026-11-04T13:27:00.811Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

The freeze's spec review reported 86 major defects on the frozen spec of change 01M6K6D6H9B7D6HW3JH5ZRXY5A. Running `reviewSpecification` read-only on that spec gives the same 86, and all 86 are `dangling_reference`: "The spec references FR-1, but that identifier is not defined", one for each of FR-1 to FR-47, NFR-1 to NFR-5 and AC-1 to AC-34. Each location is the very line that defines the id. So the detector does not read the `- FR-1:` list form the spec pipeline writes as a definition. A real contradiction would sit unseen among 86 false ones.

## Why it is not a fix for this change

The detector lives in the paqad framework and not in this repository, and it changes nothing the guard does.
