---
id: "TD-01M7DZP3HRADJM4SF7K0J8E3SW"
title: "Doctor shows no sign-in rows while a live guard runs"
kind: "gap"
severity: "low"
status: "closed"
files:
  - "packages/baori/src/cli/doctor/doctor-command.ts"
  - "packages/baori/src/cli/doctor/doctor-signins.ts"
found_in:
  change: "01M7DFD65ZN3WQZERR15QBG80R"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T21:33:45.886Z"
reopened_at: null
issue: null
closed_reason: "baori doctor takes --url and --key and reads BAORI_GUARD_URL, hands them to the guard it asks, and prints one row with what to do when that guard does not answer or refuses the key, held by packages/baori/test/doctor-signins-url.test.ts (issue 186)."
---

## What

## What

`baori doctor` reads the sign-in states through the guard binary's `guard store sign-in states`. While a guard runs it holds the embedded store, so the binary asks that guard's owner routes instead, at the default address and with the dev key, because doctor has no `--url` or operator-key flag to hand it as `baori connect` does. A guard on fakes answers. A live guard refuses the dev key, doctor treats the refusal as no answer, and its report shows no sign-in rows, with no line saying why.

Pinned by `RL-0671: doctor asks a running guard for sign-ins with no address or operator key and shows nothing when it refuses` in `packages/baori/test/connect-command.test.ts`, which shows the guard binary gets neither `--url` nor `--key-env` and doctor gives no sign-in line when it refuses.

Fix: give doctor the `--url` and `--key` flags `baori connect` takes, pass them to `signInGuard` as its running guard, and print the guard's refusal as a doctor row instead of dropping it.
