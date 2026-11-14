---
id: "TD-01M7D7BWP5ZCZXH629P6Q9HYMK"
title: "The fence lets NAT64, 6to4, IPv4-compatible and other special-use ranges through"
kind: "gap"
severity: "low"
status: "open"
files:
  - "runtime/internal/connections/fence.go"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T14:28:45.356Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

## What

`Fence.refusal` in `runtime/internal/connections/fence.go:51` refuses loopback, unspecified, multicast, link-local, RFC 1918 and ULA (IsPrivate), CGNAT and anything not global unicast. Go treats several special ranges as global unicast, so they pass: NAT64 `64:ff9b::/96` and `64:ff9b:1::/48` (they can carry a private IPv4 address), 6to4 `2002::/16`, IPv4-compatible `::a.b.c.d`, `0.0.0.0/8` other than 0.0.0.0, `192.0.0.0/24`, `198.18.0.0/15` and `240.0.0.0/4`.

## Fix

Add a deny list of these prefixes to `refusal`. For NAT64 and 6to4, decode the embedded IPv4 address and check it too. Add rows for each one to TestAC2EveryAddressOffThePublicInternetIsRefusedBeforeAByteIsSent.
