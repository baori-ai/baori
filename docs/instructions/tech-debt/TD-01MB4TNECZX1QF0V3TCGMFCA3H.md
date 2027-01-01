---
id: "TD-01MB4TNECZX1QF0V3TCGMFCA3H"
title: "The local paste page has no door: only its test opens it"
kind: "gap"
severity: "low"
status: "open"
files:
  - "docs/requirements.md"
  - "packages/baori/src/paste/paste-page.ts"
found_in:
  change: "01MB37BD0HW1KNX762YG2NNEKX"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "8999002a-ace6-41fe-855f-2c75d5ae4d18"
created_at: "2026-12-31T01:15:38.723Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

The local paste page is built and tested, and nothing opens it. `openPastePage` in `packages/baori/src/paste/paste-page.ts` is called by its test alone. So a person cannot paste a connector key, or type the people a test environment may reach, into a page on their own computer.

## Why after launch

Keys have a road that works: the setup of a connection asks for the name of the secret, and the person puts the value in the secret store of their own server. The page saves steps and changes no protection.

## What would close it

A command and a tool of the local MCP that open the page, a sink that writes to the server's secret store, and a test that the key is in no file, log or chat line.
