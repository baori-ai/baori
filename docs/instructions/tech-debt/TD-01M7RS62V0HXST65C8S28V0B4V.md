---
id: "TD-01M7RS62V0HXST65C8S28V0B4V"
title: "Subject show and erase miss records digested under memory keys older than the previous one"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "runtime/cmd/guard/memory_store.go"
  - "runtime/cmd/guard/memoryerase/memoryerase.go"
found_in:
  change: "01M7RG64VDNWGRMTKTKCM7GST9"
  issue: null
  stage: "review"
found_by: "paqad-review"
session: "cfedf89c-df15-49cf-8ac5-eeee3895c3ce"
created_at: "2026-11-19T02:11:48.161Z"
reopened_at: null
issue: null
closed_reason: "Subject show and erase also digest the subject under each key of BAORI_MEMORY_KEYS_OLDER, a bounded secret list read by name through the secrets reader beside the current and previous keys, so records two or more rotations back are found and removed (change 01M8H38H04P9R43F3F1S7BHCNW, AC-35). Live digests still use the key read at start (decisions:1968). Re-digesting old records stays with the after-launch re-seal job (section 8.3)."
---

## What

## What

`runtime/cmd/guard/memory_store.go` `rotatingUnder` digests subjects under the memory key read at guard start (`memoryrules.Derive(root).Digest`). After a memory key rotation and a restart, subject digests use the new key, so records written under the old key are no longer found by subject show and erase. `BAORI_MEMORY_KEY_PREVIOUS` only opens sealed fields; it is not used for subject lookups.

## Why it matters

An erasure request after a rotation and restart can miss a person's memory records (data protection).

## Narrowed (change 01M8GHKMM2QRQEVQD6NTV1MG49, decisions:1968)

Subject show and erase now also look up the subject's digest under the memory key read now and under `BAORI_MEMORY_KEY_PREVIOUS` (the `memory records under the previous key` part in `runtime/cmd/guard/memoryerase/memoryerase.go`), so a rotation plus a restart no longer hides the records written under the previous key (TestAC26EraseMatchesCurrentAndPreviousKeyAndHeldMessages). Live digests still use the key read at start, as decisions:1968 records. What stays open: records digested under a key older than the previous one. The erase cannot match them, and the part tells the person so in a sentence with the next step: set that older key as `BAORI_MEMORY_KEY_PREVIOUS` and erase again (TestAC28EraseNamesOlderKeysItCouldNotMatch). Re-digesting old records stays with the after-launch re-seal job (section 8.3).

## Closed (change 01M8H38H04P9R43F3F1S7BHCNW, AC-35)

BAORI_MEMORY_KEYS_OLDER is a comma separated list of up to 8 older memory keys. Show and erase digest the subject under each, never write or seal under them, and a malformed entry is refused by position. Unset or empty behaves as before. The older keys sentence now names the list.

## Fix (remaining)

Re-digest subjects as part of the section 8.3 re-seal job, so no record stays digested under a key older than the previous one.

## Fix (as first written)

On subject show and erase, also look up the digest under `BAORI_MEMORY_KEY_PREVIOUS` when it is set, or re-digest subjects as part of the section 8.3 re-seal job, and test erase across a rotation plus restart.
