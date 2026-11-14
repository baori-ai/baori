---
id: "TD-01M7ASCMH38J6HFE4977KAP93T"
title: "The Drive Picker page and sign-in redirect are not hosted; the refresh token comes from the environment"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "packages/connector-google-drive/index.js"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T15:46:00.843Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`@baori/connector-google-drive` gives `signInAddress` for Google's web-server flow, but Baori hosts neither the Google Picker page nor the sign-in redirect. The project shows the Picker on its own page, and the refresh token reaches the guard through `GOOGLE_DRIVE_REFRESH_TOKEN`, read with `env()` in `config/connections.ts`.

## Why it matters

A person cannot connect Drive from Baori itself: someone runs the sign-in once outside it and copies the refresh token into the environment, and a withdrawn consent needs the same by hand.

## Fix

Host the Picker page and the redirect in the dev server, keep the refresh token in the guard's store sealed under its key, and drop the environment variable. Replace the pinning test in `packages/connector-google-drive/test/package.test.js`.

## Rating

Re-rated as follow-up (feature) by the hardening sweep 2 re-triage on 14 November 2026 (FR-26): this is a feature still to build, not hardening debt. It stays open, with its severity unchanged.
