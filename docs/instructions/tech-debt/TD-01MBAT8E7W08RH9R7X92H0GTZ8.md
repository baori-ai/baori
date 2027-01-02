---
id: "TD-01MBAT8E7W08RH9R7X92H0GTZ8"
title: "The start of the enrol post is not reserved, so a 429 can still leave a passkey behind"
kind: "debt"
severity: "low"
status: "open"
files:
  - "runtime/internal/egret/chain/limit.go"
  - "runtime/internal/egret/passkey/enrol.go"
found_in:
  change: "01MBAK4H6081B7KD1MWRY3CNR5"
  issue: null
  stage: "review"
found_by: "paqad-documentation-sync"
session: "64ab87ed-4d65-471e-8965-4e7609366917"
created_at: "2027-01-02T09:03:59.171Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

Adding a passkey takes two starts of the limiter: the challenge and the enrol post. The challenge is refused with a 429 when the caller has no start left for the second. Nothing reserves that start. Another request from the same address between the two steps can take it, and the enrol post is then a 429 after the browser made the passkey. The server does not know that passkey. That 429 is JSON and not a page, so it does not show the line on deleting the newest passkey either.

## Why it stays

A reserved start or a limit of its own changes how many guesses a caller has in a minute (D-01MBANHVT4E6ZSEBGZSPJ654VA). `docs/drivers/server.md` says what to do: delete the newest passkey for this server, wait a minute and use the same code while it is valid.

## Fix

Reserve one start for the challenge that was given, for as long as the challenge lives, without a seventh start in any minute. Answer a 429 of the enrol post with the refusal page and its line on deleting the newest passkey.
