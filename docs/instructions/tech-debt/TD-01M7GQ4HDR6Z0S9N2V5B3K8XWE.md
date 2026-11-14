---
id: "TD-01M7GQ4HDR6Z0S9N2V5B3K8XWE"
title: "Header, cookie and multipart parameters and server variables are not called live"
kind: "gap"
severity: "low"
status: "open"
files:
  - "packages/baori/src/connectors/openapi/request-map.ts"
  - "packages/baori/src/connectors/openapi/servers.ts"
found_in:
  change: "01M7D0XX05ZQK2KE6068BS0NDH"
  issue: null
  stage: "development"
found_by: "paqad-development"
session: "ff3200d6-896d-4fa8-ad9c-7d4b5dbee0a5"
created_at: "2026-11-14T18:00:00.000Z"
reopened_at: null
issue: null
closed_reason: null
---

## What

An API description tool that needs a header or cookie parameter or a multipart body, and every tool of a description whose server holds a variable, is refused live before a key is read, with the one reason in its request block; `baori doctor` shows it as not live-callable. On fakes it plays as before. Pinned by the FR-39 tests in packages/baori/test/connector-openapi-request.test.ts (a header or cookie parameter, a multipart body) and its FR-1 test that a server with a variable refuses every tool live, and by TestAC39GuardToolsPrintsWhetherEachToolIsCalledLive.

Fix: place header and cookie parameters from the input with the fence's header rules, and encode multipart bodies, each with a fixture test.
