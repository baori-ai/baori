---
id: "TD-01MBAT8F4T6XF61HEJFDRN2MQD"
title: "The guard image runs its worker on Node 18.20.8 from dnf, which gets no security fixes any more"
kind: "debt"
severity: "medium"
status: "open"
files:
  - "docker/runtime/Dockerfile"
found_in:
  change: "01MBAK4H6081B7KD1MWRY3CNR5"
  issue: null
  stage: "review"
found_by: "paqad-documentation-sync"
session: "64ab87ed-4d65-471e-8965-4e7609366917"
created_at: "2027-01-02T09:04:00.095Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What is wrong

`docker/runtime/Dockerfile` installs Node with `dnf install -y nodejs` on Amazon Linux 2023. In the image built on the builder's machine for change 01MBAK4H6081B7KD1MWRY3CNR5 that gave Node 18.20.8. Node 18 gets no security fixes any more, and Baori itself asks for Node 26 or newer.

## Why it stays

The guard image runs `docker/runtime/worker.mjs` alone. That file uses `node:http` and `node:fs` and no Baori package, so the Node floor of Baori does not stop it. A newer Node there is a new image, which is not part of this change.

## Fix

Install a Node that still gets security fixes, pinned as the builder image is, and hold its major version with a test. Build, sign and pin the image again.
