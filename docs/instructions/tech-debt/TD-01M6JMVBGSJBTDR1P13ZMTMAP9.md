---
id: "TD-01M6JMVBGSJBTDR1P13ZMTMAP9"
title: "Decide how the living view reaches the guard across origins"
kind: "follow-up"
severity: "low"
status: "closed"
files:
  - "runtime/internal/server/protect.go"
found_in:
  change: "01M6HJYB4FX462ZEKWYV61EESN"
  issue: null
  stage: "review"
found_by: "orchestrator"
session: "185ae530-da5d-407c-b7ab-fc9502f0d005"
created_at: "2026-11-04T06:44:53.904Z"
reopened_at: null
issue: null
closed_reason: "The guard serves the view at GET /, so the page is same-origin and needs no CORS header."
---

## What

FR-33 refuses a POST from a page on another port (probe: Origin http://localhost:5173 with Sec-Fetch-Site same-site gets 403), and nothing wires http.CrossOriginProtection.AddTrustedOrigin. This does not block the living view: design 4.5 lists GET / on the guard, the view is bundled with esbuild, and a dev-server proxy works today (probe: Sec-Fetch-Site same-origin with Host localhost:5173 gets 200). A view reading the guard directly from another port never worked, before or after FR-33, because the guard sends no CORS headers and the browser hides the answer. Decide at the view milestone: serve the bundle from GET / (simplest, no new trust) or add an explicit trusted-origin flag together with CORS. Never a wildcard.
