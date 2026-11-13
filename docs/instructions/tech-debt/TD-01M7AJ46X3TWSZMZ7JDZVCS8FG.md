---
id: "TD-01M7AJ46X3TWSZMZ7JDZVCS8FG"
title: "The text-embedding-3-small price was not re-checked on OpenAI's page in run 2"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "packages/model-openai/package.json"
found_in:
  change: "01M7AASR0M80JFKT9BB2FXEVKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-13T13:39:04.714Z"
reopened_at: null
issue: null
closed_reason: "Checked 2026-11-13 on https://developers.openai.com/api/docs/pricing: text-embedding-3-small is 0.02 USD per million input tokens, as pinned; the date is in baori.prices.embeddingsChecked."
---

## What

## What

The price of `text-embedding-3-small` that the guard's model catalog uses to reserve and meter embedding calls was not re-checked on OpenAI's own pricing page during run 2: the development agent had no way to read the web. The rate stays as the earlier run recorded it.

## Why it matters

A sync report shows the embedding cost before any spend, and a scheduled sync reserves at the pinned rate against a month budget. A stale price makes both wrong in the same direction.

## Fix

Read https://openai.com/api/pricing/ (or the model's page under platform.openai.com/docs/models), compare the price per million input tokens with the one in packages/model-openai/package.json, correct it if it moved, and record the source and check date in docs/decisions-during-build.md.
