---
id: "TD-01M7HQ1A2B3C4D5E6F7G8H9J0Q"
title: "XOAUTH2 sign-in for the email connector"
kind: "follow-up"
severity: "medium"
status: "open"
files:
  - "runtime/internal/connector/mail/executor.go"
found_in:
  change: "01M7FNVXX9PZ0JY5V5HEAVN32H"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "88ee14d9-86a6-4e6d-a53d-685cbcb7466a"
created_at: "2026-11-15T19:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The email connection signs in with a username and a password read through env(), AUTH PLAIN on SMTP and LOGIN on IMAP, only over TLS. Gmail and Microsoft 365 prefer or require OAuth (XOAUTH2) for SMTP and IMAP, which the owner filed as later work (D-01M7FQ39VRK5JMQTRKPA0DX6HZ).

Fix: Add an XOAUTH2 sign-in to mail connections on the hosted per-end-user sign-in, the access token sent only after TLS.
