---
id: "TD-01M9BJ5Q1FYSDAZFCA23N7EWDJ"
title: "Gate deploy route: signed upload does not name its location"
kind: "gap"
severity: "medium"
status: "closed"
files:
  - "packages/contract/schema/location-upload.json"
  - "runtime/internal/egret/location/deploy.go"
found_in:
  change: "01M9BD4ZR4N0XEXZV89D5YHNS5"
  issue: null
  stage: null
found_by: "orchestrator"
session: "76f836f3-9f53-4084-af47-4c41624e043a"
created_at: "2026-12-08T19:30:32.043Z"
reopened_at: null
issue: null
closed_reason: "Fixed by change 01MB37BD0HW1KNX762YG2NNEKX: the signed desired state names its location, a gate refuses one that names another or none with desired-other-location before the sequence and before a repeat, a plain server refuses one that names any, and baori release --location signs it (TestAC72AnUploadGoesLiveOnlyAtTheLocationItWasSignedFor)."
---

## What

The signed desired upload taken by the gate deploy route (`PUT /_baori/v1/locations/{location}/environments/{environment}/desired`) names the environment but not the location. A replay of the same upload to a second location is refused (`desired-old-sequence`), but its first use at another location that has attached the same environment is still accepted.

Fix: add the location to the signed desired document (contract `location-upload.json` / desired schema) and refuse an upload whose signed location differs from the path. Needs Egret to sign the location too, so it is a contract change on both sides.

Found in review of change 01M9BD4ZR4N0XEXZV89D5YHNS5 (Egret asks build list, B28).
