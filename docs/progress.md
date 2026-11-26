# Baori: progress

One tracker of every feature Baori must have before release: the launch scope (L1 to L20) and every phase of the remaining build (A, B, C, D, E, H, Testing, and I for AI First). Each row says its status and where that status comes from, so anyone can check it.

**Last updated:** 25 November 2026, against `2b6caaf4`, from the documents named in each row. A status read from a document, not from a run, is marked "per the doc"; rows marked **CHECK IN REPOSITORY** were not recorded in any document and must be checked before anyone relies on them.

**How to update:** every pull request that builds an item changes its row in the same change: the status, the date, and the source (the test or the decisions-log entry that proves it). Never mark an item Built without its _Done when_ check passing. The prompt that picks the next item is [`prompts/build-next.md`](prompts/build-next.md).

**Statuses:** **Built** (its _Done when_ passes) · **Partial** (part built; the row says what is left) · **Not started** · **Decided** (a ruling with nothing to build in this repository) · **Proposed** (waits for Haider) · **External** (built in another repository) · **After launch** · **Open** (a question, not a build).

## The specifications

| Document                                                 | What it holds                                       |
| -------------------------------------------------------- | --------------------------------------------------- |
| [`requirements.md`](requirements.md)                     | What Baori is and must do (version 1.4)             |
| [`launch-scope.md`](launch-scope.md)                     | The launch items L1 to L20                          |
| [`design/remaining-build.md`](design/remaining-build.md) | Phases A to E and H, the testing layers, open items |
| [`design/ai-first.md`](design/ai-first.md)               | Phase I: AI First (items I1 to I24)                 |
| [`decisions-during-build.md`](decisions-during-build.md) | Every ruling made while building                    |

## Launch scope (L1 to L10)

| ID  | Item                                              | Status  | Source of the status                                                                               |
| --- | ------------------------------------------------- | ------- | -------------------------------------------------------------------------------------------------- |
| L1  | A first set of connectors                         | Built   | `launch-scope.md` L1 (vendor smoke against real vendors still open, TD-01M7GQ4J2T8B5M0R7C3Y6N1PZA) |
| L2  | More than one model provider                      | Built   | `launch-scope.md` L2 ("Done")                                                                      |
| L3  | Three example agents to copy                      | Partial | `launch-scope.md` L3: three projects built; the "from the create command" clause waits for I5      |
| L4  | The interface for memory and knowledge            | Built   | `launch-scope.md` L4 (13 November 2026)                                                            |
| L5  | A five-minute tracing guide                       | Built   | `launch-scope.md` L5 (15 November 2026)                                                            |
| L6  | Memory and knowledge                              | Built   | `launch-scope.md` L6 (13 November 2026)                                                            |
| L7  | About thirty connectors, and community publishing | Built   | `launch-scope.md` L7 (16 and 17 November 2026)                                                     |
| L8  | Finding a bad run                                 | Built   | `launch-scope.md` L8, the framework half (15 November 2026)                                        |
| L9  | Approvals in Slack and Teams                      | Built   | `launch-scope.md` L9 (15 November 2026)                                                            |
| L10 | Sign-in for tools per end user                    | Built   | `launch-scope.md` L10                                                                              |

The AI First launch items L11 to L20 map onto Phase I below (`launch-scope.md`, section "AI First items").

## Phase A: the two spikes (`remaining-build.md` section 5)

| ID  | Item                           | Status  | Source of the status                                                                                                                                             |
| --- | ------------------------------ | ------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A1  | The store spike                | Partial | Today line: the local half built and proven on Docker (19 November 2026); Aurora resume measured on real AWS (O8, 24 November 2026); other real-AWS numbers open |
| A2  | The Lambda spike, Baori's part | Partial | Today line: Baori's part of the local half proven under the Lambda RIE (19 November 2026); real-AWS numbers open                                                 |

## Phase B: the run engine for short processes (section 6)

| ID   | Item                                           | Status  | Source of the status                                                                                                                                         |
| ---- | ---------------------------------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| B1   | Every step is durable and recorded             | Built   | Today line; section 4.2 (18 November 2026)                                                                                                                   |
| B2   | Where a run is split into separate invocations | Partial | Section 4.2: park threshold compiled and a wait over it parks; "no run splits on time left" (per the doc, 19 November 2026). CHECK IN REPOSITORY against B18 |
| B3   | Quick and slow tools                           | Built   | Today line (D-01M7Q8MN8KGC4SSQXW7TCZ3NQG)                                                                                                                    |
| B4   | Deadlines on every parked step                 | Partial | Today line: built for slow tools and approvals                                                                                                               |
| B5   | First answer wins                              | Built   | Today line (19 November 2026)                                                                                                                                |
| B6   | Actions inside loops are never done twice      | Built   | Today line (19 November 2026)                                                                                                                                |
| B7   | Pause, stop and emergency stop                 | Built   | Today line (runtime side and its Console)                                                                                                                    |
| B8   | Resume tickets                                 | Built   | Today line                                                                                                                                                   |
| B9   | Check-back reminders                           | Built   | Today line (19 November 2026)                                                                                                                                |
| B9a  | Every timer becomes a wake from outside        | Built   | Status lines of 18 and 21 November 2026 (`TestB9aWakesFireWithProcessStopped`)                                                                               |
| B10  | Model calls are steps with a waiting mode      | Partial | Section 4.2: "no model step parks on a callback yet" (per the doc); `batch` refused at build                                                                 |
| B21  | The front desk                                 | Built   | Today line (one server); the DynamoDB desk on AWS (B29)                                                                                                      |
| B22a | The month spend moves into the run database    | Built   | Status line of 18 November 2026 (AC-65 to AC-70)                                                                                                             |
| B23  | Secrets                                        | Built   | Today line (19 November 2026)                                                                                                                                |

## Phase C: big work (section 7)

| ID  | Item                                         | Status | Source of the status              |
| --- | -------------------------------------------- | ------ | --------------------------------- |
| B11 | Connectors read page by page with a bookmark | Built  | Today line (19 November 2026)     |
| B12 | Search, or read everything                   | Built  | Today line (19 November 2026)     |
| B13 | Two loop shapes                              | Built  | Today line (19 November 2026)     |
| B14 | Checkpoints and bookmarks are Baori's        | Built  | Today line (19 November 2026)     |
| B15 | The slice policy interface                   | Built  | Today line (19 November 2026)     |
| B16 | Research is rounds of fan-out and join       | Built  | Today line (19 November 2026)     |
| B17 | The scale test                               | Built  | Today line (`baori test --scale`) |
| B18 | Heavy work outside the connectors            | Built  | Today line (19 November 2026)     |
| B20 | The run folder and its index                 | Built  | Today line (19 November 2026)     |
| B22 | Retention, cleanup and erasure               | Built  | Today line (19 November 2026)     |

## Phase D: memory and knowledge on the cloud (section 8)

| ID   | Item                           | Status       | Source of the status                                                       |
| ---- | ------------------------------ | ------------ | -------------------------------------------------------------------------- |
| 8.1  | What is built (L4, L6)         | Built        | Section 8.1; launch items L4 and L6                                        |
| 8.2  | Where they are kept on AWS     | Built        | Today line: on both store backends, through the Data API work of A1        |
| 8.3  | The memory key                 | Built        | Today line: read by name since B23                                         |
| 8.4  | Waking the database            | Proposed     | Section 8.4 (an Egret screen suggestion)                                   |
| 8.5  | A sync is a run                | Built        | Today line (19 November 2026)                                              |
| 8.6  | Sources that need a sign-in    | Decided      | Section 8.6 (set in Egret); CHECK IN REPOSITORY for Baori's side           |
| 8.7  | Embedding models               | Built        | Launch item L6 (OpenAI, OpenAI-format, local); Amazon Bedrock after launch |
| 8.8  | Close the open knowledge items | Not recorded | No status line; CHECK IN REPOSITORY (acceptance test 21)                   |
| 8.9  | The "personal data" permission | Not recorded | No status line; CHECK IN REPOSITORY                                        |
| 8.10 | What Egret may see             | Decided      | Section 8.10 (boundary canary suite R76)                                   |

## Phase E: shipping and the drivers (section 9)

| ID  | Item                                         | Status  | Source of the status                                                                                                                                                                                                                                                          |
| --- | -------------------------------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| E1  | The runtime image                            | Built   | Today line; full TypeScript agent worker in the image is an open follow-up                                                                                                                                                                                                    |
| B26 | `baori build` builds the image               | Built   | Today line (acceptance test 12)                                                                                                                                                                                                                                               |
| E2  | Signing                                      | Built   | Today line (cosign; registry proofs of 22 November 2026)                                                                                                                                                                                                                      |
| B27 | `baori ship` and `baori deploy`              | Built   | Today line (21 November 2026). `ship` is now an alias of `baori release` (I15, 26 November 2026); its hand-over to `/api/releases` is removed                                                                                                                                 |
| B28 | The driver contract and all drivers are open | Built   | Today line (server driver and the shared driver suite)                                                                                                                                                                                                                        |
| B29 | The clouds                                   | Partial | Today line: AWS built and proven on Floci; real-AWS numbers open; Azure, Google Cloud, DigitalOcean not built                                                                                                                                                                 |
| E3  | The server driver and the connector          | Built   | Today lines (20 and 21 November 2026). On DSSE since I4 (25 November 2026); moves to the trust policy in I16 (built 26 November 2026: the chain decides once the server holds a trust policy; before that the single image key still decides)                                 |
| E4  | Sign-in from Egret to the runtime console    | Built   | Today lines (21 November 2026)                                                                                                                                                                                                                                                |
| B24 | The event stream and broadcast drivers       | Built   | Today line (21 November 2026)                                                                                                                                                                                                                                                 |
| B25 | Callers who wait                             | Built   | Today line (21 November 2026)                                                                                                                                                                                                                                                 |
| E5  | Calls between agents                         | Built   | Today line (21 November 2026)                                                                                                                                                                                                                                                 |
| (E) | The public npm release pipeline              | Built   | Built 25 November 2026 (`npm-release.yml`; `test/npm-release.test.ts`, `test/workflow-guard.test.ts`, `test/npm-publish-metadata.test.ts`). The first real publish is pending a person: the npm trusted-publisher setup on npmjs.com and the GitHub environment `npm-publish` |

## Phase H: Momo and the Business Brain picture (section 10)

| ID  | Item                         | Status | Source of the status          |
| --- | ---------------------------- | ------ | ----------------------------- |
| H1  | What the learning hooks need | Built  | Today line (22 November 2026) |
| H2  | Momo, the learner            | Built  | Today line (22 November 2026) |
| H3  | The Business Brain picture   | Built  | Today line (22 November 2026) |
| H4  | Order inside Phase H         | Built  | Today line ("followed")       |

## Testing: three layers (section 11)

| ID   | Item                                | Status  | Source of the status                                                                      |
| ---- | ----------------------------------- | ------- | ----------------------------------------------------------------------------------------- |
| 11.1 | Layer 1: no cloud                   | Built   | In use by every suite                                                                     |
| 11.2 | Layer 2: an AWS emulator            | Built   | Today line (Floci, 19 November 2026)                                                      |
| 11.3 | Layer 3: a real AWS sandbox account | Partial | Open items O3 (pending) and O8 (closed 24 November 2026)                                  |
| 11.4 | Acceptance tests 1 to 21, 27 to 30  | Partial | Today line: tests 12, 13, 15 and 17 recorded as passing; CHECK IN REPOSITORY for the rest |

## Open items of the remaining build (section 12.1)

| ID  | Item                                              | Status                                    |
| --- | ------------------------------------------------- | ----------------------------------------- |
| O1  | Loop shapes and the slow tool's ticket            | Closed 19 November 2026                   |
| O2  | Results of the store spike A1                     | Open (see A1)                             |
| O3  | How fast DynamoDB removes expired items           | Open: the real-AWS sandbox run is pending |
| O4  | Each later cloud's capability answers             | Open                                      |
| O5  | Which MIT emulator covers the needed services     | Open (Floci in use for layer 2)           |
| O6  | The signing tool                                  | Closed 22 November 2026 (cosign)          |
| O7  | Wake claims, repeats, de-duplication, rate limits | Closed 22 November 2026                   |
| O8  | Aurora resume time                                | Closed 24 November 2026 (18.7 seconds)    |

## Phase I: AI First (`design/ai-first.md`)

Ordered: foundations, then session one, then going live. "Needs" lists what must be Built first.

| ID  | Item                                                  | Launch | Status      | Needs                                                                     | Source of the status                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| --- | ----------------------------------------------------- | ------ | ----------- | ------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| I1  | Every contract schema is versioned                    | L11    | Built       | nothing                                                                   | Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5): all 32 schemas versioned and marked published or internal; `packages/contract/test/schema-version-guard.test.ts` "AC: every schema is versioned and marked"                                                                                                                                                                                                                                                                     |
| I2  | The new contracts in `@baori/contract`                | L11    | Built       | I1                                                                        | Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5): the seven contracts, reader schemas, fixtures, TypeScript and Go types; `packages/contract/test/new-contracts.test.ts`, `reader-schemas.test.ts`, `common.test.ts`, `runtime/internal/contract/conformance_test.go`                                                                                                                                                                                                             |
| I3  | One signing family: DSSE, RSA-2048, keyless Sigstore  | L11    | Built       | I2                                                                        | Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5): `packages/contract/test/signing-dsse.test.ts`, `signing-keyless.test.ts`, `runtime/internal/dsse` (`test/dsse-go-acceptance.test.ts`), `test/cross-language-signing.test.ts`; S6 pending a person                                                                                                                                                                                                                               |
| I4  | C9 on DSSE and the first `contract-v1` tag            | L11    | Built       | I1, I3                                                                    | Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5): C9, the sign-in statement and the step-up confirmation on DSSE; `test/c9-dsse-go-acceptance.test.ts`, `test/signin-dsse-go-acceptance.test.ts`, `packages/contract/test/protocol-v1.test.ts`; the `contract-v1.0.0` tag is cut after merge. Desired state carries the trust policy digest and sequence only at contract 1.1.0 (change 01M8A51D590E8JVX0HGARTR4MD)                                                               |
| I5  | `baori create` and `npm create baori`                 | L12    | Not started | I2, I7 (both built)                                                       | No `create` command (`packages/baori/src/cli/main.ts`)                                                                                                                                                                                                                                                                                                                                                                                                                                      |
| I6  | The sandbox is always on, and fails closed            | L12    | Not started | I5                                                                        | Nothing writes sandbox settings                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| I7  | The case file, the scrub hook and erase               | L13    | Built       | I2                                                                        | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `test/scrub-s5-set.test.ts`, `scrub-detectors.test.ts`, `scrub-hook.test.ts`, `case-file.test.ts`, `case-safe-yaml.test.ts`, `case-hosts.test.ts`, `case-erase.test.ts`, `case-scrub-freeze.test.ts`. The plugin wiring of the hook is I11; the server half of erase is I21                                                                                                                                                     |
| I8  | The frozen case test and the attack library           | L13    | Built       | I7                                                                        | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `test/case-test-freeze.test.ts`, `case-test-attacks.test.ts`, `case-test-run.test.ts`, `egret-chain-e2e.test.ts`                                                                                                                                                                                                                                                                                                                |
| I9  | The draft living view                                 | L14    | Not started | I5                                                                        | Dashes mean run state only (`packages/view/src/diagram/edges.ts`)                                                                                                                                                                                                                                                                                                                                                                                                                           |
| I10 | The Baori local MCP                                   | L15    | Not started | I5, I9 (I7 built)                                                         | No developer MCP server                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| I11 | The Baori plugin: one source, many repos              | L15    | Not started | I7, I10; the npm release pipeline                                         | No plugin source                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| I12 | The band                                              | L15    | Not started | I11, I13; External: `baseplate`, Paqad's read surface                     | None                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| I13 | Baori's state file and heartbeat                      | L15    | Not started | I2                                                                        | None                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| I14 | The session receipt and the preview                   | L16    | Not started | I8, I9, I12                                                               | None                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| I15 | `baori release` writes the signed release bundle      | L17    | Partial     | I2, I3, I8                                                                | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `test/cli-ship-deploy-release-bundle.test.ts`, `cli-ship-deploy-release-ship-alias.test.ts`, `cli-ship-deploy-release-no-network.test.ts`, `signer-test-key.test.ts`, `signer-presence-helper.test.ts`, `egret-chain-e2e.test.ts`. Left: the native presence helpers for macOS, Windows and Linux (External; tech debt until built), so a strict release is proven with fake helpers only, and S6 real signatures wait for them |
| I16 | The connector trusts only its own signed trust policy | L18    | Built       | I3, I4                                                                    | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `runtime/internal/egret/policy` `TestC10ChainKit`, `TestNamedChainRefusals`, `TestBreakGlass`; `policyapi` `TestOutsideSignerRefusedBeforeStore`, `TestUnknownPolicyRefused`; `egret` `TestEnrolmentCheckedByMachine`; `test/policy-send.test.ts`; compose `TestComposeChainTakesPoliciesStraightToTheServer`. Egret's own check of the enrolment proof is External                                                             |
| I17 | Source upload to the customer's runtime               | L19    | Built       | I2, I16                                                                   | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `runtime/internal/egret/sources` `TestSignedUploadIdempotent`, `TestRefusedBeforeWriting`, `TestInterruptedLeavesNothing`, `TestRetentionKeepsFivePlusStaging`, `TestOrphanSweep`, `TestUploadLimits`                                                                                                                                                                                                                           |
| I18 | The sandboxed server builder                          | L19    | Built       | I17; spike S14 (passed)                                                   | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `runtime/internal/egret/builder` `TestSameLayoutAsB26`, `TestOnlyRegistry`, `TestCanariesFailTheBuild`, `TestFailClosedAndTwoSlots`, `TestBuilderNamesTheProxyByAddress`; real Docker `TestSpikeS14`, `TestEscapesFailInTheSandbox`                                                                                                                                                                                             |
| I19 | The connector runs only releases the policy allows    | L18    | Built       | I4, I16, I18                                                              | Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE): `runtime/internal/egret/gate` `TestC10ReleaseAndApprovalKit`, `TestStagingRefusals`, `TestProductionRefusalsAndTrain`, `TestStatementBinding`, `TestTwoPersonRule`, `TestVerifiedWhenLiveRecorded`; compose `TestComposeProductionNeedsTheCosignatureAndTheApproval`. Production approval needs a presence key, so a real production release waits for the native helpers of I15                                                |
| I20 | Test environments in the guard                        | L20    | Not started | I16 (built): nothing open                                                 | No reach, held messages or daily ceiling                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| I21 | Erase reaches the customer's server                   | L20    | Not started | I7, I17 (both built): nothing open                                        | None on the server. The erase request schema (`erase-request.json`) and the laptop side are built (I7); the server handler is not                                                                                                                                                                                                                                                                                                                                                           |
| I22 | Releasing from CI, on any CI system                   | L17    | Not started | I3, I15, I16, I17 (built; I15 waits only on native helpers): nothing open | The server takes CI identities for test environments, with a key or keyless for GitHub and GitLab (change 01M8AC6S95V3XSHQQ23NN0TSVE); keyless production is refused. The laptop headless mode and the CI recipes are not built                                                                                                                                                                                                                                                             |
| I23 | The environments file and many environments           | L20    | Not started | I20 (I2, I16, I18 built)                                                  | One environment per connector (CHECK IN REPOSITORY)                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| I24 | Staging explains and heals itself, from the chat      | L20    | Not started | I10, I13, I20 (I19 built)                                                 | Run state and refusal codes only (E3)                                                                                                                                                                                                                                                                                                                                                                                                                                                       |

Amended 25 November 2026 by the owner's rulings AF-D72 to AF-D79: I12, I16, I19 and I20 changed in `design/ai-first.md`; I22 to I24 added. I4 stays Built: AF-D72 takes the policy body out of desired state, and that schema change is made in I16 (see I4 in the design).

Note on I5, I7 and I11: I5 needs the case id from I7, so I7 comes first. The scrub hook's code is written and tested in I7; I11 wires it into the plugin.

### Spike confirmations while building (AF-D45)

| Spike | What is confirmed                         | With item        | Status                                                                                                                                                                    |
| ----- | ----------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| S1    | One full-lane run inside the sandbox      | I6               | Not started                                                                                                                                                               |
| S2    | Five template runs for the estimate range | External (Paqad) | Not started                                                                                                                                                               |
| S5    | The 200-case scrub test set               | I7               | Passed 26 November 2026: 100 percent caught, no clean alarm (`test/scrub-s5-set.test.ts`)                                                                                 |
| S6    | One signature per operating system        | I3               | Pending a person: the owner signs on a Mac, a Windows PC and a Linux machine (D-01M89JY5BG3NZKNYCQV51887KB); the `signing-s6` workflow verifies each in Go and TypeScript |
| S14   | The server builder                        | I18              | Passed 26 November 2026 on gVisor systrap, aarch64 (first run failed on DNS, fixed); not run on x86_64 or Kata                                                            |

### Pending a person after I1 to I4

| What                                                     | Who       | Status                                                                             |
| -------------------------------------------------------- | --------- | ---------------------------------------------------------------------------------- |
| S6: one signature per operating system                   | The owner | Pending a person                                                                   |
| The `contract-v1.0.0` tag                                | The owner | Cut after merge                                                                    |
| The npm trusted publisher for each package on npmjs.com  | The owner | Pending a person; the first real publish waits for it                              |
| The GitHub environment `npm-publish` with its protection | The owner | Pending a person                                                                   |
| The trusted-root refresh key in the shipped root signers | The owner | Pending a person (D-01M89M0EXX9QD9BS560ADA1P2X); a refresh fails closed until then |
| Two weeks of refusals counted by reason                  | The owner | Pending a person after the first release on DSSE (D-01M89JY7CZD7GT6GNJH706B40E)    |

### External dependencies of Phase I

| Dependency                                           | Repository                         | Needed by         | Status                                                             |
| ---------------------------------------------------- | ---------------------------------- | ----------------- | ------------------------------------------------------------------ |
| The band rule and the readers                        | `Eliyce/baseplate` (to create)     | I12               | External                                                           |
| The `eliyce` marketplace entry (Claude Code, Codex)  | `Eliyce/plugins` (to create)       | I11               | External                                                           |
| Homebrew formula                                     | `Eliyce/homebrew-tap` (to create)  | the Homebrew door | External                                                           |
| Hosted Baori MCP, docs API, catalog                  | `baori-docs`                       | after launch      | After launch                                                       |
| Egret's client and local MCP                         | `egret-cli` (to create)            | I15 to I19        | External                                                           |
| Native presence helpers (macOS, Windows, Linux)      | `baori-ai/baori` (not yet written) | I15, I19; S6      | External, tech debt: strict signing runs only against fake helpers |
| Intake, desired state, approvals                     | `baori-ai/egret`                   | I15, I19          | External                                                           |
| Estimate, checkpoints and auto-resume                | `Eliyce/paqad-ai`                  | I12               | External                                                           |
| Heartbeat with a process id; documented read surface | `Eliyce/paqad-ai`                  | I12, I14          | External                                                           |

### Open questions of Phase I

Listed in `design/ai-first.md` section 6; questions 4 and 5 were closed on 25 November 2026, and questions 1, 2, 3 and the production approval schema of question 9 on 26 November 2026 (owner-delegated rulings). Each of the rest blocks only the item it names: who requests keep-awake, the plugin names and folder (I11), the local MCP tool list (I10). Each now carries a **Proposed** answer there (AF-D78); a proposed answer is a default, not a ruling.
