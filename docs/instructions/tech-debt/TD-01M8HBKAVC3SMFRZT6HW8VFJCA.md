---
id: "TD-01M8HBKAVC3SMFRZT6HW8VFJCA"
title: "Fence passes NAT64, 6to4 and IPv4-compatible IPv6 forms that embed private or metadata IPv4"
kind: "gap"
severity: "medium"
status: "open"
files:
  - "runtime/internal/connections/fence.go"
found_in:
  change: "01M8H38H04P9R43F3F1S7BHCNW"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "7ce4de06-d417-4eea-9dfb-aea80fc3edb4"
created_at: "2026-11-28T15:15:23.025Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

The connection fence (runtime/internal/connections/fence.go closed/refusal) unmaps only ::ffff:a.b.c.d. IPv6 forms that embed an IPv4 address are read as global unicast and pass: NAT64 64:ff9b::/96 (and 64:ff9b:1::/48), 6to4 2002::/16, and the deprecated IPv4-compatible ::a.b.c.d. On a host behind NAT64/DNS64 a name answering 64:ff9b::a9fe:a9fe reaches 169.254.169.254, and 64:ff9b::7f00:1 reaches loopback. The delivery sender (change 01M8H38H04P9R43F3F1S7BHCNW) and every live connection share this fence.

Fix: in closed(), extract the embedded IPv4 for 64:ff9b::/96, 64:ff9b:1::/48 and 2002::/16 (bits 16-48) and ::/96 (non-zero low 32 bits), and run the same IPv4 checks on it; refuse 64:ff9b:1::/48 and 2002::/16 outright when the embedded address is not public. Add cases to the AC-14 fence test.
