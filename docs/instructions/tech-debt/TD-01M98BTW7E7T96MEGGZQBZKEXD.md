---
id: "TD-01M98BTW7E7T96MEGGZQBZKEXD"
title: "Re-attach keeps a memory key that is scheduled for deletion"
kind: "bug"
severity: "low"
status: "closed"
files:
  - "runtime/internal/drivers/aws/secrets/secrets.go"
found_in:
  change: "01M985KK65DZ04KQKHY6E2M1X5"
  issue: "119"
  stage: "documentation_sync"
found_by: "paqad-review"
session: "ced491c8-dfac-443e-af77-bd4ea1f55dbe"
created_at: "2026-12-07T13:42:02.180Z"
reopened_at: null
issue: null
closed_reason: "Fixed in change 01M985KK65DZ04KQKHY6E2M1X5: EnsureMemoryKey reads DeletedDate from DescribeSecret and calls RestoreSecret before keeping a key scheduled for deletion; secretsmanager:RestoreSecret added to the needed rights; proven by TestAC34AReattachRestoresAMemoryKeyScheduledForDeletion and TestAC34ARestoreThatFailsStopsTheAttach."
---

## What

runtime/internal/drivers/aws/secrets/secrets.go EnsureMemoryKey treats any DescribeSecret success as "key present". A secret scheduled for deletion (DeleteMemoryKey, recovery window 7-30 days) still describes, so a re-attach inside the window recreates the run database but keeps a memory key that AWS deletes when the window ends, the state F7 forbids. DeleteMemoryKey has no route caller yet. Fix: read DeletedDate from DescribeSecret and RestoreSecret (or refuse the attach with a named error) before reporting the key present; add a test.
