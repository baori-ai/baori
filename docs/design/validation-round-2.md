# Validation round 2: the contracts, tightened (2 November 2026)

The second outside review (R01 to R08) checked against Baori's goals. What it changed is folded into `first-slice-v3.md` and decision 45; this file records the facts checked and the reasoning, so the design does not have to.

## Facts checked

| Claim                                                            | Result                                                                                                                    |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| AI SDK `WorkflowAgent` keeps an approval across process restarts | Confirmed; requires the `workflow@5` runtime and `@ai-sdk/workflow`. No editing of the approved input.                    |
| AI SDK can sign approvals to the exact input                     | Confirmed, `experimental_toolApprovalSecret`; a changed input fails verification.                                         |
| Stripe may prune idempotency keys after 24 hours                 | Confirmed for API v1; reused keys with different parameters error; Stripe advises V4 UUIDs and no sensitive data in keys. |
| `node:vm` is not a security mechanism                            | Confirmed, Node's own documentation.                                                                                      |
| npm lifecycle scripts run on install                             | Confirmed; discovery without execution does not make installation inert.                                                  |

## R01 and R02: operation ids and the unknown outcome. Accepted; the developer writes nothing.

Identical inputs can be two intents, and Stripe forbids personal data in keys, which "every input field" would put there. Two separate concepts, both invisible: the operation id (retry safety, minted and persisted by the runtime before dispatch, reused by every attempt of the same intent, a changed digest under the same id refused) and the uniqueness key (`unique = ['orderId']`, an optional business rule enforced by the store). Outcome algebra for writes: `pending`, `sent`, `done`, `failed`, `unknown`. An `unknown` write is resolved in order by a same-id retry within the connector's declared idempotency retention, then `reconcile(op)`, then parking the run for a person. Acceptance evidence: two intents with identical payloads produce two effects; many retries of one intent produce one; crash before send, after send before record, and after record each produce exactly one ledger effect.

## R03: approval binds the whole action. Accepted.

Signing only the displayed fields leaves a hidden recipient, currency or account open. The runtime maps the write's full input at approval time, shows `show(c)` as the friendly projection and the full input in the details, and binds the digest of the whole input, the operation id, tool, release digest, tenant, requester, expiry and policy version. At execute time the write is refused unless the digest matches, allowing differences only in `canChange` fields and only to the approved values; a changed `canChange` value reruns the conditions. Developer surface unchanged.

## R04: purity and provenance. Scope accepted, declarations rejected.

Build-time mapping evaluation runs in a separate process under Node's permission model with a time limit; the docs state the purity rule and a lint flags `Date.now()`, `Math.random()` and imports with side effects; `node:vm` is never relied on. Run-time reads describe the executed path; at an untracked boundary labels join conservatively; `.trusted()` is audited. The view marks "reads may be incomplete" rather than inferring completeness from one run. Rejected: explicit dependency declarations by the developer, because they are a second expression of the mapping, they go stale, and they are exactly what the AI gets wrong.

## R05: reserve the whole call. Accepted (after the slice).

Reservation before an AI step: rendered input tokens plus the bounded output plus declared per-call charges, at pinned rates, across the declared scope, settled to actual usage afterwards.

## R06: the fakes boundary. Accepted, promise reworded.

In the slice: no keys loaded, no connectors activated, in-process fake systems only, an ephemeral scratch directory as the only writable path, no child processes, and the guard refusing every outbound request. Promise: "the first run has no keys and no connectors; it can only reach the fakes shipped with the example." With the sandbox (step 8): a sealed network namespace, and the promise becomes "no external effects". A test fails if any fakes-mode path reaches live I/O, at each stage with that stage's boundary.

## R07: trust material. Accepted, clarified.

The worker may hold the guard's public CA certificate. Private signing keys, provider credentials and the swap material stay with the guard; a compromised worker can ask the guard to do things it is allowed to do and nothing else.

## R08: claims tied to evidence gates. Accepted.

The milestone claims what it proves: the flow compiles to the plan, plays on fakes, pauses for an approval, continues with a changed amount. Safe recovery and race-free approvals open when their tests pass in step 7; the sealed boundary in step 8. The contract (outcome vocabulary, operation ids, the approved action) is written in the slice so those tests have something to test.

## Other points

- A database does not wake stopped compute: the scheduler is the runtime's own timer loop when a container is running, and the platform's scheduler otherwise.
- `--ignore-scripts` by default for driver packages, with an allowlist for the few that need a build step.
- The comparison with the AI SDK covers both its paths, with versions, setup effort, approval editing, restart behaviour and operating burden recorded.

## Sources

- AI SDK WorkflowAgent: https://ai-sdk.dev/docs/agents/workflow-agent
- AI SDK tool approvals: https://ai-sdk.dev/docs/agents/tool-approvals
- Stripe idempotent requests: https://docs.stripe.com/api/idempotent_requests
