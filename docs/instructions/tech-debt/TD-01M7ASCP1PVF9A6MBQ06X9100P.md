---
id: "TD-01M7ASCP1PVF9A6MBQ06X9100P"
title: "The run 2 live checks AC-16 to AC-18 have not been run"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "test/memory-knowledge-live-acceptance.test.ts"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:46:02.398Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The live checks of section 8 for run 2, AC-16 (8.1 check 5), AC-17 (8.2 check 6) and AC-18 (8.2 check 7) in `test/memory-knowledge-live-acceptance.test.ts`, are written and skip themselves without `BAORI_LIVE_SMOKE=1` and their keys. They have not been run. Notion and Drive have not been tried live either, and SharePoint has no tenant.

## Why it matters

Run 2 is done when these checks pass. Until they run, recall across a restart on Postgres, search by meaning with a real embedding model and a real Drive folder are proven on fakes and opt-in Postgres only.

## Fix

Run the three checks with the keys and a pgvector server, and try Drive and Notion live; record the outcome in the pull request and close this entry. The pinning test is the TD-titled test in `test/memory-knowledge-live-acceptance.test.ts`.

## How to run

`npm run live:check` runs AC-16, AC-17 and AC-18 of `test/memory-knowledge-live-acceptance.test.ts` with `BAORI_LIVE_SMOKE=1` set for it. It reads everything from the environment of the shell that runs it: `ANTHROPIC_API_KEY`, `BAORI_STORE_POSTGRES_URL` and `BAORI_MEMORY_KEY` for all three, `OPENAI_API_KEY` and a Postgres server with pgvector for AC-17, and `GOOGLE_DRIVE_CLIENT_ID`, `GOOGLE_DRIVE_CLIENT_SECRET` and `GOOGLE_DRIVE_REFRESH_TOKEN` for AC-18.

- With the key, the Postgres address or the memory key missing, it names the missing variables, starts nothing, makes no network call and exits 2.
- A check whose extra variables are missing is printed as skipped, naming them.
- For each check it prints pass, fail or skipped and the check's cost, then the total cost. On a failure it prints the test output after that.
- It never prints, logs or writes the key, the Postgres address or any other of those values: the test output is shown with each of them, and the address's user, password and host, replaced by `[hidden]`, and the script writes no file.
- `npm test` and the pre-push hook never run it; `test/live-check.test.ts` proves that, the missing-variable stop and the hiding, offline.

## Recording the result

The owner runs `npm run live:check` and records its printed lines (pass, fail or skipped and the cost of each check, never a key or address) in the pull request and here, under a dated line in this section. This entry stays open until that run has passed all three checks.
