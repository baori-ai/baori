---
id: "TD-01M6RGWDNDD0Q0X69GX0FMQSHQ"
title: "Existing rule scripts swallow read and parse errors, so an unreadable file counts as no findings"
kind: "gap"
severity: "medium"
status: "open"
files:
  - ".paqad/scripts/rules/baori/constitution/002-no-model-sdk.mjs"
found_in:
  change: "01M6R9MD3DG50WHCHMWZNYTYBR"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "affce20a-e7a3-4812-9451-0ba671dd150a"
created_at: "2026-11-06T13:31:01.139Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

46 lines in the existing rule scripts under `.paqad/scripts/rules/baori/` catch an error and carry on, for example `constitution/002-no-model-sdk.mjs:38`, `try { pkg = JSON.parse(text); } catch { continue; }`. A package.json that cannot be parsed then counts as no findings. The spec's AC-6 says a script that cannot parse a file never counts as no findings, and the react scripts follow it by exiting 2; the older ones do not.

## Why it is not fixed here

These scripts predate this change and each one needs its own judgement on which catch is a real file-gone case, with its own fixture.

## Follow-up

Go through the catches. A read of a tracked file or a parse that fails exits non-zero with the file named, so `npm run rules` reports the script.
