---
id: 'TD-01M79Y6NJRDMKEDGJGMCTGR7JR'
title: 'A Postgres server that asks for a clear-text password gets one, inside TLS only by default'
kind: 'risk'
severity: 'low'
status: 'open'
files:
  - 'runtime/internal/store/postgres/postgres.go'
found_in:
  change: '01M79SPBWF7HQBXNH7SZVRHYNT'
  issue: null
  stage: 'development'
found_by: 'paqad-development'
session: 'd6affb52-d3fe-4a78-914a-8a4aa29a0690'
created_at: '2026-11-13T08:30:00.000Z'
reopened_at: null
issue: null
closed_reason: null
---

## What

pgx signs in with SCRAM-SHA-256 when the server asks for it, and the guard asks for a verified TLS certificate when the url names no sslmode, but pgx has no switch to refuse a server that asks for a clear-text password. A url with sslmode=disable and such a server would send the password in clear.

## Why it matters

FR-13 says the password is never sent in clear; that holds only with TLS or a SCRAM server.
