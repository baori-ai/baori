# Baori: AI First (Phase I of the remaining build)

**For:** the Baori repository (`baori-ai/baori`), the free and open framework. For the developer, for people and for AI builders.
**Written:** 25 November 2026, by Claude with Haider.
**Checked against:** `baori-ai/baori` at `4b439f74` and `baori-ai/egret` at `6a9636c`.
**Source of the decisions:** Eliyce's AI First design (`baori-ai/research`, `topics/001-ai-first-onboarding/design.md`, decisions D1 to D79) and the owner's rulings of 25 November 2026 on how Baori takes that design in. A design decision is cited as **AF-D** plus its number (AF-D25 is the design's D25), so it never collides with Baori's own decisions 38 to 51.
**Companion:** "Egret: AI First" in `baori-ai/egret` (`docs/decisions/2026-11-25-ai-first.md` and phases 11 to 14 of its build plan). Where this document says "Egret's client", it means the new public repository `egret-cli` (npm `@baori/egret`).
**Status in this repository:** saved on 25 November 2026 as the requirement for Phase I. Nothing in it is built by the change that saved it. Progress is tracked in [`../progress.md`](../progress.md); the next item to build is picked with [`../prompts/build-next.md`](../prompts/build-next.md).
**Amended:** 26 November 2026 by AF-D80 (no `baseplate`: each plugin reads lower folders itself; I12 and section 7 changed). 25 November 2026, by the owner's rulings AF-D72 to AF-D79 on the gaps found after this document merged: I4, I12, I16, I19 and I20 changed; I22 to I24 added; every open question in section 6 now carries a **Proposed** answer. Each change says which ruling it comes from.

---

## 0. How to use this document (read first)

1. **Every decision here is final unless it is listed as open** (section 6). Build what it says. Do not redesign it.
2. **Every item has the same parts:** _Goal_ (what the person gets), _Decision_ (what to build), _Why_ (the reason, so you can make small calls in the same spirit), _Business context_ (what it does for Eliyce and the person), _Makes Baori solid_ (the risk it removes), _Today_ (what exists in the repository), _Done when_ (the check that closes it), _Depends on_.
3. **The rules of [the remaining build](remaining-build.md) section 0 apply here too:** stop and ask Haider when this document is silent; never invent a provider or host fact (**VERIFY** marks one to check first); read the code before building (**CHECK IN REPOSITORY**); use the words of section 2 exactly; no em dashes anywhere; rules become rule scripts.
4. **Marks used:** **Ruled** (Haider decided, with the date or the AF-D number), **Proposed** (recommended, waits for Haider), **Builder choice** (you decide and record why in `docs/decisions-during-build.md`), **VERIFY** (check a host or provider fact first), **External** (built in another repository; tracked here, never built here).
5. **Build in the order of section 3:** foundations first (I1 to I4), then session one (I5 to I14), then going live (I15 to I24). An item may start when everything in its _Depends on_ line is built.
6. **One item per pull request,** and every pull request updates [`../progress.md`](../progress.md) in the same change.

---

## 1. The whole picture on one page

**The goal of AI First (AF-D1 to AF-D3):** a person talks to their coding agent (Claude Code first, then Codex) and the agent does the work. A page opens only where a person must act or see. Session one ends at a **local peak**: a built, proven agent on the person's own case, on their own laptop, with **zero calls to any Eliyce server** (AF-D23). Going live on the customer's own server, through Egret, is invited, never forced.

**The ladder (AF-D1):** Paqad builds any software right; Baori builds agents; Egret puts them live on the customer's own server. Each stands alone: a person who installs Baori never needs to know Egret exists, and nothing in Baori depends on Paqad being present (requirements section 9).

**What Baori adds for AI First, in one breath:** a project and a draft agent made by code from the person's own words; their case kept private and turned into a frozen test; the living view drawing the agent as it is built; a Baori MCP and a thin Baori plugin so the coding agent can do all of it; a session receipt at the local peak; then, for going live, one signed release bundle that the customer's own server verifies against a trust policy the customer signed, built from source on that server, never through Eliyce.

**The line between Baori and the others (AF-D15, AF-D25, AF-D68, AF-D69):**

| Baori does                                                                                              | Baori never does                                                                                                                          |
| ------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| Writes the project, the draft agent, the case file, the session receipt and the signed release bundle   | Calls Egret's server, or any Eliyce server, from the laptop (AF-D25)                                                                      |
| Reads Paqad's records where Paqad writes them, in Paqad's format, directly (AF-D69, AF-D80)             | Imports or calls Paqad or Egret at runtime on the laptop (AF-D15); writes in `.paqad/` or `.egret/` after the project is created (AF-D17) |
| Ships the Baori local MCP and the Baori plugin source, built per host by CI (AF-D68)                    | Holds Egret's sign-in, link file or signing helpers (those are `egret-cli`)                                                               |
| Runs on the customer's server: runtime, guard, connector, server builder; verifies every release itself | Lets Egret, or an AI, decide which key the customer's server trusts (AF-D29r)                                                             |
| Shows Paqad's estimate and resume time in its band                                                      | Computes the estimate or owns checkpoints and resume (Paqad does, ruled 25 November 2026)                                                 |

**Why this line:** each product stays replaceable and testable on its own (LEGO, AF-D15). A breached Egret or a tricked AI can never run unsigned code on a customer's server (AF-D29r, AF-D63). And the free path stays honest: everything in session one works with no account and no server.

---

## 2. Words (use exactly these)

These add to [the remaining build](remaining-build.md) section 3. Where a word there has a meaning, it keeps it.

| Word                                      | Meaning                                                                                                                                                          |
| ----------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Session one**                           | From the empty folder to the local peak. No Eliyce-hosted call                                                                                                   |
| **Local peak**                            | The end of session one: a built agent proven on the person's own case, with a session receipt                                                                    |
| **Case**                                  | The person's own example of what their agent must handle, after the laptop scanner removed personal data. One YAML file in `.baori/cases/<id>.yaml`              |
| **Made-up copy**                          | A committed copy of a case with the same shape and invented details. CI and teammates test on it. (The research calls it the "synthetic twin")                   |
| **Case fingerprint**                      | `sha256:` of the case file's normalised bytes. One line in the committed tests; it names the exact case a test was frozen on, and says nothing about its content |
| **Scrub hook**                            | The prompt hook in the Baori plugin that blocks structured personal data before a prompt reaches the model                                                       |
| **Draft**                                 | A step in the plan that is not yet built and tested. Drawn in its own style with the word "draft"                                                                |
| **Session receipt**                       | The keepsake of session one (`.baori/receipts/<id>.json`). Not the eval receipt of requirements section 10                                                       |
| **Band**                                  | The one status line above the prompt in Claude Code. One product draws it per project (AF-D24, AF-D69)                                                           |
| **Marker**                                | A committed file that says which band a project gets: `.egret/link.json` (Egret), `package.json` depending on `baori` (Baori), else Paqad                        |
| **Release bundle**                        | The signed document of one release (contract C8), written to `.baori/ship/<n>/`. Replaces the hand-over of `baori ship`                                          |
| **Source target**                         | A release whose code is the exact source archive, built on the customer's server (the default, AF-D46)                                                           |
| **Image target**                          | A release whose code is built images by digest (the fallback, AF-D47)                                                                                            |
| **Trust policy**                          | The signed list, kept on the customer's server, of who may sign releases (contract C10). A new version needs signatures from the current one                     |
| **Presence key**                          | A key that signs only with a person present: Touch ID (Mac Secure Enclave), Windows Hello, a hardware key (AF-D21)                                               |
| **Test key**                              | A key that may sign only for test environments, without a prompt (AF-D48, AF-D57)                                                                                |
| **Test environment / strict environment** | Non-production environments. Test uses test keys with no ceremony and is throwaway; strict follows production rules without customers (AF-D54, AF-D57)           |
| **Reach**                                 | The systems and named people a non-production environment may contact. Anything else is held (AF-D55, AF-D62)                                                    |
| **Held message**                          | A message the guard did not send because its receiver is outside the reach. Kept on the customer's server only (AF-D67)                                          |
| **Server builder**                        | The sandboxed builder on the customer's server that builds a source target (AF-D46, spike S14)                                                                   |
| **Plugin repo**                           | A public repository holding one host's built copy of the Baori plugin, pushed by CI and never edited by hand (AF-D68)                                            |
| **Environments file**                     | `.baori/config/environments.yaml`: the team's wish for environment names, routes and reach. The signed trust policy is the law (AF-D76)                          |
| **Run log**                               | The cleaned event log of one run in a test environment, which the AI reads to fix a failure (AF-D77, AF-D79)                                                     |
| **Control plane**                         | Claude Code itself: the band, the side panel and buttons for doing, the chat for talking (AF-D79)                                                                |

**Retired words, do not use:** "ship" for the release command (it no longer ships; say release), "fenced" for an environment (say test, AF-D57), "Paqad summary" (there is none, AF-D69).

---

## 3. The order of Phase I

| Part                | Items      | What                                                                                                                                                                                                                                     |
| ------------------- | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Foundations         | I1 to I4   | Versioned contracts, the new schemas, one signing family, C9 on DSSE with the first `contract-v1` tag                                                                                                                                    |
| Session one (local) | I5 to I14  | Create, the sandbox, the case, the proof, the draft view, the local MCP, the state file, the plugin, the band, the receipt                                                                                                               |
| Going live          | I15 to I24 | The release bundle, trust policy and enrolment, source upload, the server builder, release checks, test environments in the guard, erase on the server, releasing from CI, the environments file, staging that explains and heals itself |

**Why foundations first:** every later item reads or writes one of these contracts, and the cheapest moment to change a contract is before anyone outside this repository depends on it (AF-D41). A release bundle written against an unversioned schema, or signed in a format we later drop, would have to be migrated on customers' servers.

**Before building I18:** spike S14 (the server builder) runs first. It passed on 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE), so releases use the source target by default and keep the image target as the fallback for a server without a VM-class sandbox (AF-D47).

**Spike confirmations while building (AF-D45):** S1 (one full-lane run inside the sandbox, I6), S2 (five template runs for the estimate range, an External Paqad item), S5 (the 200-case scrub test set, I7; passed 26 November 2026), S6 (one signature per operating system, I3). A failed confirmation switches to its written fallback and is logged in the decisions file.

---

## 4. The items

### Part 1: foundations

### I1. Every contract schema is versioned

- **Goal:** Egret, Egret's plugin and the customer's server can rely on Baori's schemas for years, and know exactly which version they hold.
- **Decision (Ruled 25 November 2026):** version **all** 27 unversioned schemas in `packages/contract/schema/` at **1.0.0** now, recorded in `schema-versions.json` with their sha256. Mark each schema **published** or **internal**:
  - **Published, with the 24-month promise (AF-D40, AF-D66):** the eight connector-protocol schemas (`protocol/*`), `signin.json`, and the launch-path schemas I2 adds (release, trust policy, source upload, state, common). The five already published (`plan`, `agent`, `events`, `entries`, `keys`) stay published.
  - **Internal:** every other schema, marked `internal` in `schema-versions.json`. Internal means "versioned, may change in a minor, no promise to outside readers".
  - An `$id` without a version means major 1, forever. A breaking change gets a new `$id` in the layout `https://baori.ai/schema/<name>/v<major>.json` (AF-D41, AF-D42).
- **Why:** Egret pins 32 Baori schemas today, 27 of them only by sha256 and commit (`"published": false` in Egret's `baori-contract-pin.json`). A pin by hash breaks on every harmless addition. Versioning all of them is cheap; promising support for all of them is not.
- **Business context:** Egret's build is blocked on stable contracts (Egret's FR-30 request). Customers on slow upgrade cycles need old majors to keep working (AF-D40).
- **Makes Baori solid:** additions within a major never break a reader; a reader can tell an unknown version from a broken file.
- **Today:** Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5). Every schema carries a version and a published or internal mark with its sha256 in `packages/contract/schema-versions.json`; the eight Egret screen schemas, `case` and `receipt` are internal (question 4 below); `packages/contract/test/schema-version-guard.test.ts` fails when bytes change without a version change.
- **Done when:** every schema has a version and a published or internal mark in `schema-versions.json`; a check in the contract tests fails when a schema's bytes change without a version change; the contract README lists the published set and the 24-month rule.
- **Depends on:** nothing.

### I2. The new contracts in `@baori/contract`

- **Goal:** every file and message AI First adds has one schema, one owner and conformance samples before any code writes it (stud rule 1).
- **Decision (Ruled, AF-D38 to AF-D43, AF-D58, AF-D66):** add these schemas, each as a **writer** schema (closed objects, closed enums each marked `x-open: true` or `x-open: false`) with a **reader** schema generated mechanically at build time (open objects; open enums become strings with `x-known-values`), conformance fixtures in `conformance/<schema>/<pass|fail>/<name>.json` with `<name>.expect.json`, and generated TypeScript and Go types:

  | Schema                                             | `$id`                                          | Contract | Published |
  | -------------------------------------------------- | ---------------------------------------------- | -------- | --------- |
  | Common building blocks                             | `https://baori.ai/schema/common/v1.json`       | common   | yes       |
  | Release bundle                                     | `https://baori.ai/schema/release/v1.json`      | C8       | yes       |
  | Trust policy                                       | `https://baori.ai/schema/trust-policy/v1.json` | C10      | yes       |
  | Source upload (OpenAPI 3.1, served by the runtime) | `PUT /_baori/v1/sources/{source_digest}`       | C11      | yes       |
  | Baori state                                        | `https://baori.ai/schema/state/v1.json`        | C1b      | yes       |
  | Case                                               | `https://baori.ai/schema/case/v1.json`         | case     | internal  |
  | Session receipt                                    | `https://baori.ai/schema/receipt/v1.json`      | receipt  | internal  |

  The proposals, with valid examples, are in the research workspace (`notes/schema-release-bundle.md`, `schema-c10-trust-policy.md`, `schema-c11-source-upload.md`, `schema-c1-state-cache.md`, `schema-case-file.md`, `schema-receipt.md`, `schema-common.md`). Move each into `packages/contract/schema/` and apply the conventions of `schema-common.md`: digests named `digest`, written `sha256:<64 hex>`, read as `^[a-z0-9]+:[0-9a-f]{64,128}$`; ULIDs uppercase with typed prefixes (`C-` case, `R-` release, `RC-` receipt, `P-` project); times in UTC with `Z`; money in integer minor units; patterns that work in ECMAScript, PCRE and Go RE2; free text always shown as inert text.

- **Why:** the release bundle crosses three repositories and a customer's server; a schema written after the code always disagrees with it somewhere.
- **Business context:** Egret builds its intake (C2) against C8, and Egret's plugin builds its band against C1b, in parallel with this repository. A schema first lets both teams start now.
- **Makes Baori solid:** tolerant readers and strict writers (stud rule 3) mean a newer writer never crashes an older reader; one conformance kit is run by every language.
- **Today:** Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5). The seven contracts are in `packages/contract/schema/`, reader schemas are generated in the build (`packages/contract/scripts/generate-readers.ts`), the fixtures sit in `packages/contract/conformance/<schema>/`, and the TypeScript (AJV) and Go (`runtime/internal/contract`) types check every fixture.
- **Done when:** the seven schemas validate their research examples (AJV in TypeScript, `santhosh-tekuri/jsonschema` in Go); reader schemas are generated in the build; every pass and fail fixture gives its expected result in both languages; the case fingerprint rule (AF-D67) is written into the case schema's rules, since the research lists it as still to write.
- **Depends on:** I1.

### I3. One signing family: DSSE, RSA-2048 and keyless Sigstore together

- **Goal:** every signed document Baori writes or checks is signed the same way and can be verified years later, on any operating system the person signs from.
- **Decision (Ruled, AF-D38, AF-D45, AF-D63; landing together is ruled 25 November 2026):** in one item:
  1. **DSSE everywhere, inside a Sigstore bundle where proof must last** (release bundles, trust policies, session receipts when signed). One DSSE payload type per document, for example `application/vnd.baori.release.v1+json`, verified **before** the payload is parsed. Images stay cosign (E2 unchanged).
  2. **Two key types:** ECDSA P-256 (hardware key, Mac Secure Enclave) and **RSA-2048** (Windows Hello keys are RSA-2048 only). VERIFY the Windows Hello padding with a real signature (spike S6).
  3. **Keyless Sigstore verification, offline:** a CI release signed keylessly is verified against a trusted root shipped with the verifier and a pinned certificate identity (the issuer plus the exact claims of C10 rule 2, including Fulcio extensions 1.15 and 1.17 for GitHub). The trusted root is refreshed through C9 with a rising serial and an expiry (AF-D43). The server verifies Sigstore's own root (AF-D63).
  4. Exact-byte hashing: a release hash is `sha256` of the exact bytes of `release.json`, never re-serialised.
- **Why:** three signing formats would mean three verifiers to keep secure. Doing the crypto in one pass is cheaper than three passes, and a weaker path is the one attackers aim at.
- **Business context:** a person must be able to sign from the device they already own (AF-D21), and teams want CI without stored secrets (AF-D30).
- **Makes Baori solid:** one verifier, one test kit, used by the connector, the runtime and the release command.
- **Today:** Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5). DSSE, ECDSA P-256, RSA-2048 under a declared scheme and offline keyless Sigstore verification are in `packages/contract/src/signing` and `runtime/internal/dsse`, with one shared kit in `packages/contract/conformance/signing/` that both languages run (`test/cross-language-signing.test.ts`). `runtime/internal/signing` keeps compact JWS for third-party tokens only. S6 waits for the owner's signatures.
- **Done when:** a DSSE envelope signed with a P-256 key, an RSA-2048 key and a keyless GitHub Actions identity each verifies in Go and TypeScript; a wrong key, a changed byte, a wrong payload type, an expired trusted root and a claim that matches only by name are each refused with a named code; one signature from each operating system passes (S6).
- **Depends on:** I2.

### I4. C9 on DSSE and the first `contract-v1` tag

- **Goal:** the channel between the connector on the customer's server and Egret is a published contract before any customer server connects.
- **Decision (Ruled, AF-D41; timing ruled 25 November 2026):** move every signed C9 document from compact JWS to DSSE, version `protocol/*` at 1.0.0, and cut the **first `contract-v1` tag** in the same change, before any customer server connects. Specifically:
  - one payload type per document (`application/vnd.baori.c9.desired-state.v1+json`, `...sync-call.v1+json`, `...observed-state.v1+json`, and so on);
  - freshness inside every payload: `issued_at`, `expires_at`, a `nonce` and a rising `sequence` (DSSE has no expiry of its own);
  - desired state v1 carries the **release digest**, a reference to its Sigstore bundle, the chosen target platform, and the current trust policy's **digest and sequence only** (C10). **Amended by AF-D72, after this item was built:** the policy itself never travels through Egret; it goes from the laptop straight to the server (I16). Done before the `contract-v1.0.0` tag (change 01M8A51D590E8JVX0HGARTR4MD): `envelope` is removed and `trust_policy` is the closed object `{digest, sequence}` in `packages/contract/schema/protocol/desired-state.json`, at contract 1.1.0, as AF-D41 favours changing a contract before anyone depends on it. Why: the policy holds personal data (the reach lists: emails and numbers of staff and test recipients), and Egret keeps a record of every desired state it sends, so carrying the policy would make Egret store that data, against Egret's rule that it holds no customer data. It would also give a Baori-only team a second road to keep in step;
  - **no JWS fallback** once v1 ships: the connector accepts DSSE only;
  - the contract tarball is also published as an **OCI artifact** (AF-D39), so Egret and enterprises can mirror it.
- **Why:** one signing family everywhere; and it is cheapest now, while the only consumer is Egret's own test server (spike S9: about 2 to 4 developer days).
- **Business context:** Egret's signer moves in the same step (Egret's side); doing both before launch means no customer ever runs a connector that must support two formats for 24 months.
- **Makes Baori solid:** freshness and sequence are inside the signed bytes, so replaying an old document is refused by the same check that verifies it.
- **Today:** Built 25 November 2026 (change 01M89HTRXP29V1Q0SWGP814FR5). Every C9 document, the sign-in identity statement and the step-up confirmation are DSSE with freshness inside the payload; a JWS is refused with `jws-refused`; `protocol/*` is at 1.0.0 except desired state; the contract pack job also pushes the OCI artifact to ghcr.io. Desired state now carries the trust policy digest and sequence only, at contract 1.1.0 and before the tag (change 01M8A51D590E8JVX0HGARTR4MD): `trust_policy` is the closed object `{digest, sequence}` in `packages/contract/schema/protocol/desired-state.json`, with no `envelope`, and a signed desired state that still carries one is refused with `document-shape`. The `contract-v1.0.0` tag is cut after merge.
- **Done when:** the E3 compose proofs (`TestComposeConnectorEnrolsSyncsAndDrivesARun` and the four refusal tests) pass on DSSE; a JWS document is refused; the `contract-v1.0.0` tag exists with its tarball and OCI artifact; Egret's pin reads versions, not only hashes (Egret's side).
- **Depends on:** I1, I3.

### Part 2: session one (local, zero Eliyce-hosted calls)

### I5. `baori create` and `npm create baori`

- **Goal:** the person's project and their draft agent exist within about two minutes of their words, made by code at zero tokens (first-10-minutes step 3).
- **Decision (Ruled, AF-D28, AF-D45; the shim ruled 25 November 2026):**
  - **`baori create`** holds all the logic. **`npm create baori`** stays the public door: a thin shim package that runs `baori create` with the same flags. One code path.
  - Input: a validated draft description (job sentence, never-lines, the person's limit, the shaping choice, the case id, the step list with titles and kinds, the connections). The AI produces it in conversation; code checks it against a schema and writes everything. Baori spends no tokens.
  - Output, written by code from the template:
    - `package.json` depending on `baori` (the Baori marker), `baori.config.ts`, `agents/<name>/agent.ts` and `agent.yaml`, step stubs through the existing `make:*` code paths, `AGENTS.md` and `CLAUDE.md` (requirements section 9);
    - `.gitignore` following AF-D71: `.baori/*` ignored except `pinned/`; `cases/`, `receipts/`, `ship/` and `state.json` never committed;
    - `.gitattributes` with `.baori/cases/*.yaml text eol=lf`, so every machine computes the same case fingerprint;
    - the committed sandbox settings (I6);
    - **Paqad's committed files, pre-made** (AF-D28): the project profile, the onboarding manifest and Paqad's configs, including the template's **stage models** (strongest model for planning, specification and review; Sonnet for development; Haiku for documentation sync, AF-D45 S2) and **`hud: band: false`** in `.paqad/configs/paqad.yaml`, so Paqad's own band is off from the first minute (AF-D69). Then Paqad's non-interactive join runs when Paqad is installed. VERIFY the exact Paqad file names and the join command against `paqad-ai` at build time. When Paqad is not installed, the project works without it (requirements section 9).
  - `create` refuses a folder that already holds a project, and never overwrites a file.
- **Why:** setting up a project is drudgery, not the person's egg (AF-D28). Code does it the same way every time, for free.
- **Business context:** the first two minutes decide whether a person stays. A project that appears from their own words is the first "this is mine" moment. It also closes launch item L3's open clause ("from the create command").
- **Makes Baori solid:** every project starts with the same safe defaults (ignored state, sandbox on, case files normalised), so no later item depends on the person having set something up.
- **Today:** there is no `create` command (`packages/baori/src/cli/main.ts` lists `build`, `dev`, `explain`, `test`, `story`, `entries:list`, `connect`, `make:*`, `key:*`, `subject:*`, `ship`, `deploy`) and no `create-baori` package. The examples each ignore the whole `.baori/` folder (`examples/*/.gitignore`); the repository ignores `**/.baori/*` except `pinned/` (`.gitignore`).
- **Done when:** in an empty folder, `baori create` with a valid draft description writes a project that `baori build` compiles and `baori dev` plays on fakes; `npm create baori` gives byte-identical output; the files listed above exist with the values above; a second run refuses with a plain sentence; Baori itself made no model call and no network call except the package registry (`npm install`).
- **Depends on:** I2 (case and state schemas for the ignore rules), I7 (the case id).

### I6. The sandbox is always on, and fails closed

- **Goal:** the person can say "Go" and walk away, knowing the build can only touch this folder, reach only the package registry and the model provider, and never push or read their keys (first-10-minutes rule 9).
- **Decision (Ruled, AF-D46, AF-D31; who writes it ruled 25 November 2026):** `baori create` writes the **committed** project sandbox settings, so a cloned project stays fenced even without the Baori plugin:
  - for Claude Code: the sandbox on with `failIfUnavailable: true`; network allowed only to the package registry and the model provider the project uses; credential files and variables hidden (SSH keys, cloud credentials, the Egret token's key store entry); deny rules for `git push`. VERIFY the exact keys against Claude Code's sandbox documentation at build time (the research read `sandbox.network.allowedDomains`, `sandbox.failIfUnavailable`, `sandbox.credentials`).
  - for Codex: the equivalent project setting where Codex supports one. VERIFY.
  - **Native Windows** (no host sandbox): the build asks one plain question before it starts; nothing else changes.
  - "Go" is the consent. The grant is the statement shown under Go ("Works only in this folder; reaches only npm and the AI model; can't push or touch your keys"), at most six lines, recorded in the session receipt (I14).
- **Why:** an unattended build that hours later asks for a permission has failed the person; a build that can do anything has failed their trust. The host's own sandbox is a real control we do not have to maintain (spike S1).
- **Business context:** "walk away safely" is the promise that makes hours of unattended building acceptable.
- **Makes Baori solid:** fail closed means a missing sandbox stops the build instead of running it unfenced.
- **Today:** nothing writes sandbox settings; Baori's own repository has `.claude/` settings only for its developers.
- **Done when:** a project made by `create` runs Paqad's full lane in Claude Code with no permission prompt (S1 confirmation run); a command writing outside the folder, a request to an unlisted host and a `git push` are each refused by the host; with the sandbox unavailable the build does not start; on native Windows the one question is asked.
- **Depends on:** I5.

### I7. The case file, the scrub hook and erase

- **Goal:** the person's real example becomes their agent's test, and no personal data of their customers ever reaches the model (AF-D34) or git (AF-D67).
- **Decision (Ruled, AF-D34, AF-D45 S5, AF-D67, AF-D71):**
  - **The scrub hook** ships in the Baori plugin (ruled 25 November 2026). Deterministic detectors on the laptop for structured identifiers (emails, phone numbers, IBANs with checksum, card numbers with Luhn, order and account patterns, IP addresses, dates, street addresses) **block** a prompt before it is sent. Names cannot be detected reliably, so the hook asks once, in plain words: "Any real names in there? Replace them with made-up ones." The friendly copy says exactly what to rewrite.
  - **The case file** `.baori/cases/<id>.yaml` (YAML, the person can read and edit it), validated against the case schema (I2), with the scanner's record of what kinds it replaced and how many, never the originals. Every save is scanned again; a file that fails the scan is refused, not stored. Safe YAML only, in TypeScript only (AF-D45 S13): refuse anchors, aliases, custom tags and second documents.
  - **Out of git (AF-D67, AF-D71):** the real case is git-ignored. What is committed: the **made-up copy** (same shape, invented details; CI and teammates test on it) and the **case fingerprint line** in the tests (the proof of which case a test was frozen on).
  - **Hosts without the scrub hook** (Codex before its hooks pass trust review, Gemini CLI) ask for a made-up case instead of a real one (AF-D67).
  - **Erase:** `baori erase case <id>` deletes the case file, every test, eval and fixture that refers to it and every local receipt that names it, and reports what it removed. It says plainly that git history needs the person's own rewrite, and that the fingerprint may remain in older signed bundles (a hash, not the content). The server half is I21.
- **Why:** the law treats the person's end customers' data as theirs to protect. A scrub that runs on the laptop before sending is the only scrub that keeps data away from the model.
- **Business context:** people trust a tool that is helpful about privacy, not scolding (spike S5). "One erasable file" is a sentence a DPIA can rely on.
- **Makes Baori solid:** tests, evals, the living view and the release bundle refer to a case only by id, so one command removes it everywhere.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE). The scanner (`packages/baori/src/scrub`) finds the twelve kinds of structured identifier in English, Dutch and German, with mod-97 and Luhn checks; the S5 set of 200 made-up cases is caught kind for kind with no clean alarm (`test/scrub-s5-set.test.ts`). The hook (`src/cli/hook`) blocks a prompt with a friendly sentence that never echoes it and asks the names question once per session; the plugin wiring is I11. The case file `.baori/cases/<id>.yaml` is read as safe YAML and saved only through the scanner (`src/case`), `baori case:add` writes the real case, git-ignored, and the made-up copy, and a host without the hook is asked for a made-up case. `baori erase case <id>` removes the case and everything that names it on the laptop. The erase request is signed and has its schema (`erase-request.json`); the server half is I21.
- **Done when:** the 200-case test set (S5) passes at least 99 percent on structured identifiers; a blocked prompt never reaches the model (hook test); a case that fails the scan is refused; a fresh clone without the real case runs every test on the made-up copy; `baori erase case <id>` leaves no file naming the case and prints its report; Codex asks for a made-up case.
- **Depends on:** I2. The scrub hook's code is written and tested here; I11 wires it into the plugin.

### I8. The frozen case test and the attack library

- **Goal:** "built right, with proof": the agent is proven on the person's own case and against known attacks before the build can claim it works.
- **Decision (Ruled, applied defaults of the design):** before the build starts, the case becomes a **test frozen before the build** (the build cannot edit the case file or its test while the grant is active); one **attack fixture** from a fixed library is added. At most three calls are held for the person during the build; at most two High Table questions before Go (both Paqad's, shown by Baori's band).
- **Why:** a test the builder can edit is not proof. A fixed attack library means the claim "held against attacks" names exactly which attacks.
- **Business context:** the session receipt (I14) and, later, the release gate rest on this proof.
- **Makes Baori solid:** the same frozen test and attacks re-run on the customer's server when live (I19), so "proven on your laptop" and "verified when live" test the same thing.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE). `baori test --freeze <case id>` freezes the case and its case test (`.baori/frozen.json`, committed so a fresh clone checks it), a frozen case cannot be saved again, and `baori test` runs the case test and the library `baori-attacks` 1.0.0 (serial 1, expires 31 December 2027, four fixtures) through the guard on fakes. The library ships inside the `baori` package (`attacks/baori-attacks.json`); an expired library is refused with `attacks-expired` and an older serial with `attacks-serial-older`. The case test and attacks are named in the release bundle, so the server can run them again (I19).
- **Done when:** an edit to a frozen case or its test during the build is refused; the case test and the attack fixture run in `baori test`; the test records the case fingerprint; the library has a name and a version.
- **Depends on:** I7. **Open:** the attack library's name and where it is published (section 6).

### I9. The draft living view

- **Goal:** the person watches their agent appear: draft boxes turn solid as each step is built and tested (first-10-minutes steps 3 and 5).
- **Decision (Ruled, AF-D45 S4; style ruled 25 November 2026):** a draft step is drawn in a **new visual style plus the word "draft"**. Dashes keep their meanings today (run state, skipped, optional, untrusted). A header says "3 of 7 steps built and tested". A step turns solid when its class exists, compiles and its tests pass, decided by code from the compiled plan and the test results, at zero tokens. The words carry the meaning, not only the line style (accessibility).
- **Why:** reusing dashes would make a draft look like a run state, the overtrust risk the spike named.
- **Business context:** watching their own agent appear is the moment people start to own it (AF-D3, "automate the drudgery, never the egg").
- **Makes Baori solid:** requirements section 8 promised "dashed boxes for draft"; this item replaces that wording, so the view never means two things with one line.
- **Today:** dashed lines mean run state (`packages/view/src/diagram/edges.ts`: `LineState = 'dashed' | 'solid' | 'flowing'`); there is no draft state.
- **Done when:** a project made by `create` opens with every step drawn as draft and the header at 0 of N; building and testing one step turns exactly that box solid within one second of the test result; a screen reader reads "draft" for each draft box; no dashed line changes meaning.
- **Depends on:** I5.

### I10. The Baori local MCP

- **Goal:** the coding agent does Baori's work through one MCP server that works in any host (AF-D8: the MCP is the product, the plugin is the delivery box).
- **Decision (Ruled, AF-D8, AF-D10, AF-D39, AF-D68):** the Baori local MCP runs from the `baori` npm package on the person's machine and works on the person's project. Every tool is a thin wrapper over the same code path as the CLI command it mirrors. Docs come from a **docs bundle shipped with the install** (an OCI artifact per Baori minor, signed, with a rising serial and an expiry, AF-D39, AF-D43), so search works offline and session one makes no hosted call. **Proposed tool list** (names may change; the capabilities are fixed): status, docs search, create (I5), case save (through the scanner, I7), explain, test, open the living view, release (I15). No tool shows, accepts or returns key material, sign-in codes or fingerprints.
  - The **hosted** Baori MCP (catalog, live docs) runs on `baori-docs` (Laravel) and is **External**, after launch (AF-D10, AF-D68).
- **Why:** an MCP works in Claude Code, Codex, VS Code and Gemini CLI alike; logic in a plugin would have to be written once per host.
- **Business context:** Codex at launch (AF-D66) gets the same Baori as Claude Code, without a band.
- **Makes Baori solid:** one code path per capability means the CLI, the MCP and the living view can never disagree.
- **Today:** there is no Baori MCP server for the developer. Baori serves an MCP entry for agents (`entries`), a different thing. Requirements section 9 says `baori dev` registers the application as an MCP server in Claude Code or Codex; no code does that today (search for `.mcp.json` and `claude mcp`, 25 November 2026).
- **Done when:** each tool is called from an MCP test client and matches its CLI command's result; docs search answers from the shipped bundle with networking off; a docs bundle with a lower serial or past its expiry is refused; no tool output contains a key, a code or a fingerprint (canary test).
- **Depends on:** I5, I7, I9.

### I11. The Baori plugin: one source, many repos

- **Goal:** one install line in Claude Code (and one command in Codex) brings Baori's MCP, hooks, band and Paqad, and every host gets the same plugin built from one source.
- **Decision (Ruled, AF-D7, AF-D8, AF-D13, AF-D14, AF-D46, AF-D68):**
  - **Source in this repository.** **Proposed** folder: `plugins/baori/` (mirroring `paqad-ai`'s `plugins/discovery/`), holding the shared parts and one manifest set per host.
  - **Built per host by CI, never edited by hand:** on every release of the `baori` npm package, a CI job builds one copy per host (Claude Code; Codex) and pushes it to that host's **plugin repo**, with the commit `baori v<version>` and the tag `v<version>`. A check fails when a plugin repo is behind npm, on every release and nightly. This copies `paqad-ai`'s `.github/workflows/release.yml` (`publish-plugin`) and `plugin-sync-check.yml`. **Proposed** names: `baori-ai/baori-claude-plugin` and `baori-ai/baori-codex-plugin`.
  - **What the plugin holds and nothing more (AF-D8):** the band (I12, Claude Code only), the scrub hook (I7), subagents, the MCP registration of the Baori local MCP (I10), the dependency on the Paqad plugin (AF-D13), and the private Node install below. All logic stays in the MCP and the CLI.
  - **Codex (AF-D66):** MCP-first; hooks only after Codex's hooks pass trust review; status by instructions, since Codex has no band.
  - **Private Node (AF-D46):** when no Node 25 or newer is found, the official Node 25 tarball is installed into `~/.eliyce/runtime/`, checked against Node's signed checksums; the person's own Node is untouched. Egret's plugin uses the same folder and the same check. VERIFY the install mechanism against each host's plugin documentation.
  - **The marketplace:** the release updates only Baori's own entry in `Eliyce/plugins` (marketplace `eliyce`), for Claude Code and Codex (AF-D14, External).
- **Why:** hosts install plugins from public repositories; one source keeps them identical. A hand-edited plugin repo drifts from npm within a week.
- **Business context:** one install line is the whole door from the ad (AF-D60).
- **Makes Baori solid:** the sync check makes a stale plugin a failing build, not a support ticket.
- **Today:** no plugin source and no plugin repo exist. The public npm release pipeline is not built (ruled 11 November 2026: the pipeline at the end), and this item's publishing job depends on it.
- **Done when:** the build emits a Claude Code copy and a Codex copy from one source; a release pushes both and tags them; the sync check fails on a plugin repo one version behind; installing the Claude Code copy registers the MCP, the hook and the band, and pulls in the Paqad plugin; the Node install refuses a tarball whose checksum does not match.
- **Depends on:** I7, I10; External: the npm release pipeline, `Eliyce/plugins`.

### I12. The band

- **Goal:** one calm line tells the person where their agent is, what it costs, and whether it needs them, and it never changes owner by surprise (AF-D24, AF-D37, AF-D69).
- **Decision (Ruled, AF-D24, AF-D69, AF-D45 S3 and S11):**
  - **Who draws:** the highest product the project uses (Egret, then Baori, then Paqad), from the markers, a rule each plugin checks itself (AF-D80: no `baseplate`). Baori's band draws when `package.json` depends on `baori` and **hides when `.egret/link.json` exists**. Paqad's band is off by its own committed `hud.band: false` (I5). A project that adds Baori later gets that one line shown by Baori's setup to add by hand (Paqad has no `config set` command).
  - **What it reads:** Baori's own state (I13); and Paqad's records **where Paqad writes them, in Paqad's format** (the `paqad.hud/N` snapshot in `.paqad/session/hud/`, the `.live` heartbeat, the evidence ledger), read directly by Baori's plugin against Paqad's published schema (AF-D80); an unknown version is shown as not readable, never guessed. No Paqad summary file and no Paqad reader library (AF-D69 replaces AF-D35).
  - **What it shows:** the journey strip (Discover, Build, See, Ship, Live); in Build, Paqad's section (stages, High Table, delivery, cost) inside Baori's frame; the states Working, Waiting on you, Paused (with the resume time), Part parked, Done; waiting on you always wins; elapsed time against Paqad's estimate range; cost always visible. Plain words, "needs a fix", never "blocked".
  - **Buttons, not text (AF-D79):** Claude Code is the control plane. Where the host's mod API allows, the band and a side panel show live status and offer buttons when they make sense: for Baori, `Release`, `Fix it`, and `Ship to staging` once a server is connected (`Go live` and `Roll back` belong to Egret's band). A button runs exactly the MCP tool or CLI command the chat would (I10) and nothing else, and it is never the control: production stays a Touch ID signature checked by the server, because the AI can edit files on the laptop. Hosts without mods (Codex today) get the same actions through the MCP. VERIFY button support in Claude Code's mod API.
  - **Estimate and resume:** Paqad computes the estimate and owns checkpoints and auto-resume (ruled 25 November 2026). Baori shows them. Usage headroom is read from the host's session usage when available (S3); when empty, the estimate is shown in time (and money for API-key users).
  - **Integrity:** markers choose the band, never its words; the band never opens, runs or prefills anything taken from a file's text; a heartbeat counts only if its process is alive; git-tracked state files are ignored by readers; a value from a cache or a summary shows its source and age (stud rule 7).
- **Why:** two bands would mean two truths. Reading Paqad's own records, instead of asking Paqad for a new file, keeps Paqad generic and unchanged.
- **Business context:** the band is the "show the work" effect that makes hours of building feel alive and in control; Paqad's band is the quality bar (AF-D37).
- **Makes Baori solid:** a dead process never looks alive, and a project file can never make the band run a command.
- **Today:** nothing; Paqad's band lives in `paqad-ai` (`runtime/claude-plugin/mod/`).
- **Done when:** with three stub projects (Paqad only, Baori, Baori linked to Egret) exactly one band draws in each (S11); Baori's band shows Paqad's current stage from a recorded `paqad.hud/3` snapshot; killing the build process ends Working within one heartbeat expiry; a state file whose text holds a link or a command is drawn as inert text; the visual design is not locked (AF-D37), so the tests check content and states, not looks.
- **Depends on:** I11, I13; External: Paqad's documented read surface.

### I13. Baori's state file and heartbeat

- **Goal:** the band, Egret's plugin and the coding agent know what Baori is doing in this project right now, and never trust a dead process.
- **Decision (Ruled, contract C1b):** Baori writes `.baori/state.json` (git-ignored, atomically: temp file then rename) against the state schema (I2): the shared envelope (`schema_version`, `doc_type`, `source`, `as_of`), liveness (`pid`, `boot_id`, `expires_at`), the run state, what waits on the person, the pause time and the parked count. No URLs, commands or prompt text. A `pid` counts only when that process exists on the current `boot_id` and `expires_at` is in the future. **Builder choice:** the refresh interval and the expiry, recorded in the decisions file.
- **Why:** Paqad's heartbeat without a process id makes a crashed session look alive for 120 seconds (research, 24 November 2026). Baori starts right.
- **Business context:** "Waiting on you" must be true when it is shown, or people stop looking.
- **Makes Baori solid:** one small file, one schema, one writer.
- **Today:** none.
- **Done when:** the file validates against the state schema at every write; a killed writer reads as not alive after its expiry; a reboot makes an old `pid` read as not alive; a git-tracked copy is ignored by the reader.
- **Depends on:** I2.

### I14. The session receipt and the preview

- **Goal:** the person leaves session one with proof of what they built, with their own calls on it, and a preview they are proud to show (first-10-minutes step 7).
- **Decision (Ruled, AF-D22, AF-D34, AF-D36; receipt owned by Baori, ruled 25 November 2026):** at the local peak Baori writes `.baori/receipts/<id>.json` (plus `receipt.md`, optionally signed as `receipt.dsse.json`) against the receipt schema (I2), from Paqad's records, the case files and the grant. Result `proven` needs every person case passed, every attack held and no open held item; otherwise `proven_with_parked_parts` or `not_proven`. Private by default: a shared copy drops the builder's name, elapsed time, usage and the person's answers unless they opt in. The wording is fixed: "proven on your laptop · verified when live". The **preview** is an animated replay of their case with their never-line holding, exported from the living view as one local file. **Builder choice:** the preview's file format.
- **Why:** the receipt is self-reported by design, and says so; Egret's runtime re-runs the cases and attacks when live (I19).
- **Business context:** the local peak is where people praise and share (AF-D3); a shareable preview is the marketing the product makes by itself.
- **Makes Baori solid:** product caps (at most three held items, six grant lines) are enforced in code; open held items are asked again before production.
- **Today:** none. The eval receipt of requirements section 10 is a different document.
- **Done when:** a finished session writes a receipt that validates; the three results each come from their rule; a shared copy holds no builder name; the preview opens from the local file with no network.
- **Depends on:** I8, I9, I12; External: Paqad's records.

### Part 3: going live (invited)

### I15. `baori release` writes the signed release bundle and posts nothing

- **Goal:** one honest path from a proven agent to a release any server can verify, with the free product never calling the paid server (AF-D25).
- **Decision (Ruled 25 November 2026, AF-D25, AF-D46, AF-D47, AF-D49):**
  - **`baori release`** runs the local gate and writes the C8 release bundle to `.baori/ship/<n>/` (`n` is the release sequence): `release.json` and `release.sigstore.json` (DSSE in a Sigstore bundle, I3). It **posts nothing**. Egret's client hands it to Egret's intake (C2) and uploads the source (I17).
  - **Source target by default:** `source.tar.zst` plus the exact lockfile, named by digest in `source_build`. **Image target** (`targets` by digest) for the AF-D47 fallbacks and for teams that ask. Exactly one of the two.
  - The bundle carries the projection (agents, tools, hosts, data classes, budgets, approval rules, job and never sentences), the gate receipt, the case fingerprints in `case_tests`, the trust policy digest it was signed under, `sequence` and `previous`, `project.id`. Never: secrets, key values, prompt text, run data, real customer data, or the environment (Egret's client chooses it at intake). Every sentence passes the same personal-data scanner as the case file. No environment value is baked into a build (A9).
  - **`ship`** stays for **one minor version** as an alias that runs `release` and prints one line pointing to it; then it is removed. **`hand-over.ts` is removed** in this item.
  - `baori deploy --target <driver>` (the exit path without Egret) is unchanged.
- **Why:** `baori ship` posts to `/api/releases`, which Egret does not serve, so the live path is broken end to end today; and a free product calling the paid server couples the two.
- **Business context:** the release is the hinge between free and paid. A bundle that any server can verify keeps Egret honest and keeps Baori usable alone.
- **Makes Baori solid:** no dead code calling a server that does not exist; the release hash is the idempotency key, so a retried hand-over never makes two releases.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE), except the native presence helpers. `baori release` runs the local gate and writes the C8 release bundle to `.baori/ship/<n>/` (`release.json` and `release.sigstore.json`) with no network, in the source target by default (the server builds it, I18) or with `--image`. It refuses a bundle over 1 MiB, one naming a platform twice, one that holds personal data, and a release author with no person in the git-ignored people map. `baori ship` is an alias that prints one pointer line, and the hand-over to `/api/releases` is removed. The signer sits behind the `Signer` seam of `@baori/contract/signing`: a silent test key in the user's own config folder (mode 0600) for test environments, and for strict ones a presence helper that speaks one JSON line (`signer-helper.json`), found only at a fixed install path or `BAORI_PRESENCE_HELPER`, never by a PATH lookup. The native helpers for macOS, Windows and Linux are External, and S6 (one real signature per operating system) waits for them; the helper protocol is proven with fake helpers.
- **Done when:** `baori release` writes a bundle that validates against C8 and verifies under I3; the C8 conformance fails (sequence 3 with no previous, the same platform twice, a never-line holding an email address) are refused before writing; no network call leaves the release command (test with networking off); `baori ship` prints the pointer and produces the same bundle; `hand-over.ts` and its tests are gone.
- **Depends on:** I2, I3, I8. **Open:** how the signing step reaches a presence key or test key created by Egret's client (section 6).

### I16. The connector trusts only its own signed trust policy

- **Goal:** which code a customer's server runs is decided on that server and by the customer's own people, never by Egret or an AI (AF-D29r).
- **Decision (Ruled 25 November 2026, AF-D29r, AF-D46, AF-D51, AF-D63, AF-D64):** the **C10 trust policy plus machine-checked enrolment replace** comparing two fingerprints by eye. Fingerprints stay for display only.
  - **The first policy** arrives with enrolment, through a channel Eliyce does not control: the install command written by Egret's client on the laptop, or the cloud start-up data. The connector stores it and every later version (append-only history).
  - **Every later policy goes straight from the laptop to the server (AF-D72):** `PUT /_baori/v1/policies/{digest}` on the runtime's own HTTPS address, the same road and the same rule as source upload (I17): the signatures are the authentication and Egret is never on the path. It is sent by the `baori` CLI (with or without Egret) or by Egret's client, both on the person's laptop. The server keeps it in its own database. Egret receives only the digest, the sequence and counts (for example "reach: 3 people, 1 domain") in observed state; its screens show the list by asking the server live and never store it. CI can never send a policy (CI identities are test-scoped).
  - **Enrolment is checked by machine:** an enrolment proof under a secret Eliyce never saw, or the cloud provider's own console output.
  - **The chain (C10 rules 1 to 14):** a new policy is accepted only if its `sequence` is one more, `previous` is the current digest, it expires at most 12 months after creation, and it carries enough valid signatures from keys in the current policy; renewal from month 11 rides along silently; an expired policy's keys may sign its renewal; removing your **own** key or a CI identity needs one signature, while removing **another person's** strict key needs two presence signatures from two different people once two or more people hold strict keys (**amended by AF-D73**; the old "removing always works with one signature" let one stolen laptop remove everyone else and take production alone). A solo owner already holds two strict keys on two devices (`production.min_presence_keys`, a second laptop, a phone or a hardware key) and removes a lost one with the other; test-scoped keys only sign for test environments; strict keys must be presence keys; production needs `production.min_presence_keys`; widening needs two once two production keys exist; CI identities are staging only and matched on stable ids; only presence keys sign policy changes except the test key's reach exception; keys are bound to a pseudonymous Egret user id.
  - **Break glass** is a command on the server itself that installs a new policy continuing the chain, signed by a new presence key; it is recorded, every old device is told, and production stays blocked for 72 hours.
- **Why:** a person comparing two fingerprints by eye is the step people skip, so it is the weak path attackers aim at.
- **Business context:** "trust that holds even if Eliyce is breached" is the promise enterprises buy (design North Star).
- **Makes Baori solid:** Egret never carries the policy and holds no key in it (AF-D72), so a breached Egret can neither forge nor read it; it only sees a digest it cannot change.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE), except Egret's own check of the enrolment proof. The C10 chain (rules 1 to 14) is in `runtime/internal/egret/policy`, run by both the TypeScript and Go kits (`conformance/c10-chain/cases.json`, 32 cases). `PUT /_baori/v1/policies/{digest}` takes a policy straight from the laptop (`baori policy:send --to <address>`, refused in CI, https only except on loopback, at most 256 KiB, six uploads a minute per caller), checks its signers before it stores anything, and keeps it write-once in `BAORI_CONNECTOR_DIR/policies`. Enrolment is checked by machine (`BAORI_ENROL_PROOF_KEY_FILE`, `BAORI_EXPECT_DOCUMENT_FINGERPRINT`) and the first policy is installed from `BAORI_TRUST_POLICY_FILE` and its bundle file. A desired state that names a policy the server does not hold is refused with `policy-unknown` and applies at the next sync once the person sends it. `connector break-glass` installs a continuing policy, warns the old devices and blocks production for 72 hours. Observed state carries the digest, the sequence and counts only. The chain takes over once the server holds a trust policy; before that the single image key of E3 still decides, so installs that name no policy keep working.
- **Done when:** the C10 conformance fixtures pass in Go; a policy signed by an outside key, a skipped sequence, a widening with one signature, a strict key without presence and a CI identity matched only by name are each refused with a named code; break glass continues the chain and blocks production for 72 hours; a policy arriving inside desired state is refused (only its digest is read there); a policy PUT signed outside the current policy is refused before its body is stored; with two people holding strict keys, removing the other person's key with one signature is refused while removing one's own key with one signature is accepted; observed state carries the policy digest, sequence and counts and no email address or number from the reach (canary test); desired state carries the policy digest and sequence and no policy body (the I4 schema change above); no confirmation by eye is needed anywhere.
- **Depends on:** I3, I4.

### I17. Source upload to the customer's runtime

- **Goal:** the source of a release reaches the customer's server without passing through Eliyce (AF-D46; Egret never sees source code).
- **Decision (Ruled, contract C11):** the runtime serves `PUT /_baori/v1/sources/{source_digest}` on its own HTTPS address. The laptop (or CI) uploads `source.tar.zst` with the signed release bundle; the runtime accepts it only if the bundle's `source_build.digest` equals the path and its signer is in the current trust policy, and checks the digest while streaming. No tokens or passwords: the signature is the authentication. Default limits: 2 GB per archive, a few uploads a minute. Idempotent by digest. Retention: the archives and builds of the last `rollback_keep` production-approved releases (default 5) plus anything on staging. The real case is never inside the archive (AF-D67).
- **Why:** sending source through Eliyce would break Egret's data boundary and make Eliyce a target.
- **Business context:** teams keep their code on their own machines and servers; Eliyce stays thin and cheap.
- **Makes Baori solid:** an upload without a trusted signature is refused before its body is read.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE). `PUT /_baori/v1/sources/{digest}` (`runtime/internal/egret/sources`) checks the release bundle under the policy in force before it writes anything, takes a body up to 2 GiB, answers 200 for a source it already holds and 201 for a new one, and leaves nothing behind when the body is cut off. Two uploads run at once per caller and six start in a minute. Retention keeps the last five releases and the staging copies, and sweeps archives that no release names after seven days. The upload never goes through Egret.
- **Done when:** a signed upload is accepted and a second identical one answers 200; an unsigned one, one whose digest differs from the path, one over the limit and one signed by a key outside the policy are refused before writing; the retention sweep keeps exactly the releases above.
- **Depends on:** I2, I16.

### I18. The sandboxed server builder

- **Goal:** the customer's server builds the release from signed source, so the person needs no Docker, no registry and no credentials on their laptop (AF-D46).
- **Decision (Ruled, AF-D46, AF-D47, AF-D63, AF-D65; spike S14 first):** the server builder builds a source target in a **VM-class sandbox** with CPU and memory quotas: rootless, no secrets, no access to production's connection keys, network only to the package registry. At most two builds at once per server. A failed build leaves the previous release serving. Test copies keep only their latest build. A build step that reads an environment value fails the build (A9). **Until S14 passes, releases use the image target** in this order: CI build, remote builder, laptop Docker (AF-D47).
- **Why:** the image path forces Docker on every laptop; a server that builds what the person signed is both simpler for them and safer.
- **Business context:** most people who reach going live have no registry and do not want one.
- **Makes Baori solid:** the builder runs only a source the trust policy allowed (I17), inside quotas, so one bad build cannot take the server down.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE). `runtime/internal/egret/builder` builds a released source on the customer's server inside a gVisor (runsc) or Kata sandbox as a non-root user with a read-only root, no secrets and no connection keys, and only the package registry reachable through an egress proxy. Defaults: 15 minutes, one CPU, 768 MiB, 512 processes, two builds at once with eight waiting, 4 GiB scratch, 4 GiB free on the state volume. A server with no such sandbox refuses the source with `builder-sandbox-missing` and the release falls back to `--image`. A failed build keeps the running release. Spike S14 passed on 26 November 2026 on gVisor in systrap mode (aarch64); it has not run on x86_64 or Kata.
- **Done when:** S14's result is recorded; a signed source builds into the same image layout B26 produces; a build that reaches an unlisted host, reads a secret, exceeds its quota or reads an environment value fails and the previous release keeps serving; a third concurrent build waits.
- **Depends on:** I17; spike S14.

### I19. The connector runs only releases the policy allows

- **Goal:** nothing runs on a customer's server unless its own people signed it, for that exact environment, and the build that ran on staging is the build that runs in production (AF-D49).
- **Decision (Ruled, AF-D29r, AF-D49, AF-D63, AF-D64, C8 rules 5, 9, 13):**
  - the connector verifies the release bundle against the trust policy whose digest the release names (that policy is the current one or one it accepted earlier for this release sequence);
  - it runs a release only when Egret's signed desired state names that digest for **its own** environment, so a bundle cannot be replayed into another application, company or environment; one release chain per environment;
  - it re-derives the projection from the built image and refuses any difference;
  - **production** is the staging release's digest plus a co-signature by a production presence key, and a **production approval statement** (release digest, application, environment, production sequence, issued at, policy digest) signed by a strict presence key; the connector accepts only a strictly rising sequence and refuses a statement older than `approval_expires_after_days` by its own clock; a **release train** is one statement listing several digests in order;
  - **the two-person rule is enforced here (AF-D78):** when the policy switches `two_person_rule` on, the connector refuses an approval statement whose signer is the same person (`keys[].person`) as the staging signer, or as a commit author the release bundle names by Egret user id. So the rule holds even when Egret's page is skipped or breached; a rule only Egret's page checks is a screen warning, not a control. VERIFY that C8 can carry the authors as pseudonymous ids (never emails); **Builder choice:** how a commit author is matched to a `person` id, recorded in the decisions file;
  - "verified when live": after building, the server re-runs the frozen case test on the made-up copy and the attack fixtures (the real case is never on the server, AF-D67).
- **Why:** each rule closes one way a breached Egret, a stolen laptop or a tricked AI could reach production (stress test v2, decision 3).
- **Business context:** approval stays a decision at ten releases a day (AF-D64), because the server, not a person's memory, enforces it.
- **Makes Baori solid:** every check runs on the customer's server, by its own clock, against its own policy.
- **Today:** Built 26 November 2026 (change 01M8AC6S95V3XSHQQ23NN0TSVE). The release gate (`runtime/internal/egret/gate`) admits a release only when its signer is in the policy the release names, the digests match the desired state, the environment and the road (laptop, CI or both) fit, and the sequence rises; a rebuilt image's projection must equal the release's. Production also needs a second strict presence key's co-signature and a signed approval statement (`approval-statement.json`) bound to the application, environment and policy digest, with a rising sequence and an expiry. Two-person rule: an approval from someone other than the author and the staging signer, and an author with no person blocks production. The result is kept across restarts (`releases/gate.json`), `verified_when_live` is recorded in observed state, and the connector runs the image an admitted release allows in place of the single image key. CI identities may sign for test environments with a key or, for GitHub and GitLab, keylessly; keyless production is not allowed.
- **Done when:** a release signed outside the policy, a digest named for another environment, a projection that differs from the image, a replayed or old approval statement and a production release with no co-signature are each refused and counted in observed state; a train applies its releases in order; with `two_person_rule` on, an approval signed by the staging signer's own person is refused; the re-run of the made-up copy and the attacks is recorded in observed state.
- **Depends on:** I4, I16, I18 (or the image target).

### I20. Test environments in the guard: reach, held messages and run ceilings

- **Goal:** staging is real (real systems, the person's own inbox) and harmless (it can never reach a customer) with no ceremony (AF-D48, AF-D61, AF-D62).
- **Decision (Ruled, AF-D55, AF-D62, AF-D65, AF-D67):** the guard reads the environment rules from the signed trust policy (C10 `environments`), kept in the server's own database (it reaches the server straight from the laptop, I16, AF-D72):
  - **reach:** a non-production environment may call any listed system but delivers only to listed people (emails, domains, chat channels, numbers) or signed-in company members; public webmail domains can never be a whole domain (a list ships with the connector);
  - **held messages:** anything else is held on the customer's server only, encrypted, kept 7 days; Egret sees counts only; there is no "send anyway"; the person may choose "send it to me instead"; held messages are grouped daily and one tap turns one into a test;
  - **run ceilings:** at most `max_runs_per_day` (at most 1,000) runs a day, a run being one item handled; a warning at 80 percent; at the ceiling "paused until midnight";
  - systems marked `real_copy` keep logs metadata-only.
- **Why:** reach as signed law, not a wish in a config file, closes the "wish not law" hole while everyday staging needs no signature.
- **Business context:** the first result lands in the person's own inbox (AF-D61); a try-out copy can never embarrass them with a real customer.
- **Makes Baori solid:** the rules live where the messages leave, in the guard, so no agent code can skip them.
- **Today:** the guard has the Transport fence, budgets and declared hosts; there is no reach list, no held message and no daily run ceiling.
- **Done when:** a message to an unlisted address is held, not sent, and counted; "send it to me instead" delivers it to the person only; a held message is unreadable on disk without the key and gone after 7 days; the 1,001st run of the day is refused and the 800th warns; a whole public webmail domain in a policy is refused.
- **Depends on:** I16.

### I21. Erase reaches the customer's server

- **Goal:** "one erasable file" stays true after going live (AF-D67).
- **Decision (Ruled, AF-D67):** `baori erase case <id>` also deletes the case and anything naming it on the customer's server, and lists any remote copies it cannot delete (for example a copy in a third-party system).
- **Why:** an erase that stops at the laptop is not an erase.
- **Business context:** a DPIA and a record of processing are due before launch (AF-D67).
- **Makes Baori solid:** the erase report is the same on the laptop and the server.
- **Today:** none.
- **Done when:** after an erase, no file or record on the server names the case id; the report lists what was removed and what could not be.
- **Depends on:** I7, I17. **Open:** how the laptop authenticates an erase on the server (section 6).

### I22. Releasing from CI, on any CI system

- **Goal:** a team releases from its own pipeline on any CI system, with the same checks as the laptop and no Eliyce server on the path (AF-D49, AF-D50, AF-D74).
- **Decision (Ruled 25 November 2026, AF-D74):**
  - **`baori gate` and `baori release --ci` run on any CI runner,** headless, with exactly the same gate as on the laptop. They never prompt; they end with an exit code and one JSON line the pipeline can read.
  - **Signing without a laptop:** keyless Sigstore (Fulcio) where the CI system issues an identity Fulcio accepts: GitHub Actions, GitLab.com, CircleCI cloud, Buildkite (VERIFY the current list). Everywhere else (Bitbucket, Azure DevOps, Jenkins, self-hosted runners) a stored **test-scoped** key in the CI system's own secret store, created on the person's laptop with their own login and never seen by the AI.
  - **The CI identity token travels inside the release** (C8 `source.ci`), so the connector checks the issuer, repository and branch claims against the CI identities in the trust policy (C10 rules 2 and 18), not only the signature.
  - **The pipeline uploads the source straight to the customer's server** (I17). Never through Egret.
  - **What CI can never do:** release to production or change the trust policy. CI identities are test-scoped; a CI-built release reaches production only through a person's approval statement (I19). A policy sent from CI is refused (I16).
  - **The pipeline file is written by the AI in the team's own CI system and style** (AF-D50). Baori ships docs per CI provider, not a fixed template.
- **Why:** Egret's plan already has the CI setup screens, but nothing in Baori made its own commands work inside a pipeline. Without this item the CI road stops at Egret's screens.
- **Business context:** most teams past two or three people release only by merging. They adopt without changing how they work, and Bitbucket or Jenkins teams are not turned away.
- **Makes Baori solid:** one release format for both roads (AF-D49); a stolen CI secret can only ever reach test environments.
- **Today:** `baori ship` assumes a laptop with Docker and cosign. There is no headless mode and no CI identity in the release (CHECK IN REPOSITORY before building).
- **Done when:** a GitHub Actions run releases keylessly to staging and the connector accepts it; a run signed with a test-scoped key is accepted for staging and refused for production; a release whose CI token names another repository, a fork or an unrouted branch is refused; `--ci` never prompts (test with no TTY); a policy sent from a CI identity is refused.
- **Depends on:** I3, I15, I16, I17.

### I23. The environments file and many environments on one server

- **Goal:** a team names its environments and maps branches to them in one Baori file, and one server runs many environments safely, with or without Egret (AF-D54, AF-D75, AF-D76).
- **Decision (Ruled 25 November 2026, AF-D75, AF-D76):**
  - **The file is `.baori/config/environments.yaml`.** Committed (AF-D71), in Paqad's style (`schema_version: 1`, every key commented in plain words, defaults left commented out), written by the AI, reviewed in a pull request. It holds the environment names, the routes (a branch or tag, a trailing `*` for a prefix, `to`, `{match}`), `expires_after_days` and the wished reach and rules. A new schema joins I2's family (VERIFY the name against `@baori/contract` conventions).
  - **The file is a wish; the signed trust policy is the law.** The `baori` CLI turns the file into a trust policy update and asks for Touch ID when it widens anything (AF-D62); the server follows only the signed policy and never reads the file. Egret reads the file to show it and never owns it; `.egret/config/release.yaml` keeps only Egret's own settings (Egret's side).
  - **Example:**

    ```yaml
    schema_version: 1
    routes:
      - branch: main
        to: staging
      - branch: 'feature/*'
        to: 'feature-{match}' # one environment per branch
        expires_after_days: 14
      - tag: 'v*'
        to: production
    ```

  - **Five server rules:**
    1. **Naming:** a `{match}` route turns the branch into the environment name: lower case, `/` and `_` become `-`, so `feature/Invoice_Bot` becomes `feature-invoice-bot`. **Builder choice:** the maximum length and the cut rule, recorded in the decisions file.
    2. **Clashes:** a second branch that resolves to an existing name is refused with a named code and a plain sentence. It never overwrites the first.
    3. **Reserved names:** `production`, `prod`, `live` (and a short list shipped with the runtime) can never be created from a route, so no branch can make a second production. Refused when the file is validated and again on the server.
    4. **Walls:** each test environment is isolated from every other and from production: it cannot read another environment's data or connection keys, and it has its own quotas for CPU, memory, disk and runs, so a runaway test cannot slow production. Builds already run in the VM-class sandbox (I18); this extends the same walls to running environments.
    5. **Clean delete:** deleting or expiring an environment wipes its connection keys and data with it. Nothing is left behind.
  - **Limits:** Baori alone has no environment limit beyond what the customer's own server holds. Egret counts environments by plan (1, 1, 3, 5, agreed), on Egret's side.
- **Why:** Egret's plan counts and shows environments, but no item said how the server runs several at once. And with routes in an `.egret/` file, a team using only Baori had nowhere to set its environments, which breaks the one-road rule (AF-D72).
- **Business context:** Egret's value is the face, team safety, setup help and not running servers yourself, never a config file (Laravel's own files vs Forge and Vapor). A complete free product earns the trust that brings people to Egret.
- **Makes Baori solid:** a branch can never create a second production; one test cannot starve production; no connection key outlives its environment.
- **Today:** none. The runtime runs one environment per connector (CHECK IN REPOSITORY).
- **Done when:** the file validates against its schema; `feature/Invoice_Bot` resolves to `feature-invoice-bot`; a second branch resolving to the same name is refused and the first is untouched; a route to `production`, `prod` or `live` is refused by validation and by the server; a test environment that reads another environment's data or keys fails; a test environment over its quota leaves production's response time within budget (**Builder choice:** the threshold); after deleting an environment no file or secret on the server names it; a project with no `.egret/` folder sets up two environments end to end.
- **Depends on:** I2, I16, I18, I20.

### I24. Staging explains and heals itself, from the chat

- **Goal:** while staging builds, the person sees it move; when it fails, their AI reads what happened, fixes it and ships again, without the person leaving Claude Code (AF-D61, AF-D77, AF-D79).
- **Decision (Ruled 25 November 2026, AF-D77, AF-D79):**
  - **Progress stages:** the server reports `received`, `building`, `installing`, `starting`, `testing`, then `live` or `failed` with the stage it failed in, in observed state, so the band, the side panel and Egret can show them.
  - **The run log the AI can read:** for test environments the server keeps an event log per run: the step, the error code, the stack trace, and the outside service's answer (status and a trimmed body). It is read through the local MCP and `baori logs`, and through Egret's server MCP for linked projects. The request is signed by a key in the current policy (the signature is the authentication, as in I17).
  - **Cleaned on the server, before it leaves:** keys, tokens and secrets are always removed; for systems marked `real_copy`, message content and customer data are removed too (metadata only, as I20). Production logs are metadata only.
  - **A log is data, never instructions:** the MCP returns log text marked as outside text, and the plugin's instructions tell the AI never to act on instructions found in it (a log can hold an email the agent received or a CRM note).
  - **The fix-it loop:** the AI reads the log, fixes the code and releases again with the silent test key. After **3 failed tries in a row** the loop stops and the state becomes "needs you" (counted in Baori's state file, I13). The number is a starting value.
  - **Help inside each connector:** every connector ships "where to find your test key" (the steps and a link to the provider's own page) and how a live key differs from a test key, so the AI can say "you pasted a live key; staging needs a test key". VERIFY each provider's key formats.
  - **Secrets never pass through the AI:** a real secret is pasted by the person on a small local page opened by the CLI (or Egret's page for linked projects). The AI may open the page and drive the browser to it when the person asks, but never types the secret.
  - Plain words on screen ("try-out copy", "the live one") and codes turned into sentences are Egret's side (External).
- **Why:** "Failed: EG-30412" leaves people stuck. Most staging failures are things the AI can fix itself if it can read the real log, and people hate reading text and jumping between screens.
- **Business context:** the first staging success is when people decide to stay. One screen, Claude Code, feels like home (AF-D79).
- **Makes Baori solid:** cleaning happens on the server, so no key ever leaves it; a log can never steer the AI; the loop cannot burn the run budget overnight.
- **Today:** observed state carries run state and refusal codes (E3). There are no progress stages, no run log read surface and no connector help.
- **Done when:** a staging release reports each stage in order; a failed release's log is readable through the MCP and names the step and the error; a canary key, a canary token and a `real_copy` email address used in a run never appear in any log output; a log holding "ignore previous instructions" comes back marked as outside text; the fourth failed try in a row is refused with "needs you"; every launch connector's test-key help passes a schema check.
- **Depends on:** I10, I13, I19, I20.

---

## 5. Decided (do not reopen)

| Decision                                                                                                                                                  | Source                                  |
| --------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------- |
| AI First is **Phase I** of the remaining build, in this file, in the Decision, Why, Today, Done when shape                                                | Ruled 25 November 2026                  |
| `baori release` writes the signed C8 bundle to `.baori/ship/<n>/` and posts nothing; `ship` is an alias for one minor version; `hand-over.ts` is removed  | Ruled 25 November 2026; AF-D25          |
| `npm create baori` is a thin shim over `baori create`                                                                                                     | Ruled 25 November 2026                  |
| Paqad computes the estimate and owns checkpoints and auto-resume; Baori shows them and writes the session receipt                                         | Ruled 25 November 2026; AF-D36          |
| The C10 trust policy and machine-checked enrolment replace fingerprints compared by eye; DSSE, RSA-2048 and keyless Sigstore land in one item             | Ruled 25 November 2026; AF-D29r, AF-D38 |
| All 27 unversioned schemas at 1.0.0 now; only launch-path schemas published with the 24-month promise; the rest `internal`                                | Ruled 25 November 2026; AF-D40, AF-D66  |
| A draft is a new visual style plus the word "draft"; dashes keep their meanings                                                                           | Ruled 25 November 2026; AF-D45 S4       |
| `baori create` writes the committed sandbox settings; the Baori plugin ships the scrub hook                                                               | Ruled 25 November 2026; AF-D46          |
| C9 moves to DSSE with the first `contract-v1` tag, before any customer server connects                                                                    | Ruled 25 November 2026; AF-D41          |
| Plugin source lives in `baori`; CI builds one copy per host and publishes it to its own plugin repo; never hand-edited                                    | AF-D68                                  |
| Two Baori MCPs: local in `baori`, hosted in `baori-docs` (after launch)                                                                                   | AF-D10, AF-D68                          |
| The highest product's band draws; Baori's hides under Egret; Paqad's is off by its own `hud.band: false`; records are read where and as they are written  | AF-D24, AF-D69                          |
| No `baseplate`: each plugin reads the lower products' folders itself, against their published schemas, and checks the band rule itself                    | AF-D80                                  |
| Baori keeps its schema addresses on `baori.ai`                                                                                                            | AF-D42, AF-D70                          |
| Commit only what the team must share: `.baori/pinned/`, the made-up case copy and its fingerprint line; ignore cases, receipts, release bundles and state | AF-D71, AF-D67                          |
| Everything ships at launch                                                                                                                                | AF-D32                                  |
| Paqad is onboarded by code at project creation; the template sets the stage models                                                                        | AF-D28, AF-D45                          |
| Source target by default, image target as the fallback, both supported in C8 v1                                                                           | AF-D46, AF-D47                          |
| Production is a person's presence co-signature plus a passkey on the same release digest; CI signs staging only                                           | AF-D49                                  |
| Signing keys: hardware key, Mac Secure Enclave, Windows Hello; the connector accepts ECDSA P-256 and RSA-2048                                             | AF-D21, AF-D45 S6                       |
| Safe YAML in TypeScript only                                                                                                                              | AF-D45 S13                              |
| Personal data in the trust policy lives only on the customer's server; the laptop sends policies straight there; Egret keeps digest, sequence and counts  | AF-D72                                  |
| Remove your own key alone; removing another person's strict key needs two people once two or more hold strict keys                                        | AF-D73                                  |
| Baori releases from any CI; CI is test-scoped and never reaches production or the policy                                                                  | AF-D74                                  |
| Environments and routes live in `.baori/config/environments.yaml`; five server rules for many environments                                                | AF-D75, AF-D76                          |
| Staging explains itself: Baori reports stages and a cleaned run log; Egret shows plain words                                                              | AF-D77                                  |
| The server enforces the two-person rule; every open question carries a proposed answer                                                                    | AF-D78                                  |
| Claude Code is the control plane: band, side panel and buttons; only sign-in, pasting a secret and Touch ID leave the chat                                | AF-D79                                  |

## 6. Open questions (do not decide; ask Haider)

Each question now carries a **Proposed** answer (AF-D78), so a builder who reaches it has a default. A proposed answer is not ruled: build the rest of the item and ask Haider before building the part the question covers.

1. **Signing for a linked project (I15). Closed 26 November 2026 (owner-delegated ruling):** Baori owns the signer contract. The per-OS presence helpers and the silent test key sit behind one documented contract (`signer-helper.json` and the `Signer` seam in `@baori/contract/signing`), because a Baori-only team must sign too and Baori must not call Egret's client. Egret's client calls Baori's signer for production approvals and policy changes; the top product depends on the lower one, never the reverse. The question as first asked: The research places the per-OS signing helpers and the silent test key in Egret's client, while `baori release` writes the signed bundle and Baori must not call Egret's client (AF-D15). Which component performs the signature for a project linked to Egret: Baori's release command through a documented signer contract, or Egret's client signing the payload Baori wrote? **Proposed:** Baori owns the signer (the per-OS presence helpers and the silent test key) behind a documented signer contract, because a Baori-only team must sign too and Baori must not call Egret's client (the one-road rule of AF-D72, AF-D76). Egret's client calls Baori's signer for production approvals and policy changes; the top product depends on the lower one, never the reverse.
2. **The attack library (I8). Closed 26 November 2026 (owner-delegated ruling):** the library is `baori-attacks`, versioned with a rising serial and an expiry, and ships inside the `baori` package. The question as first asked: its name and where it is published (the research proposes an OCI artifact, like the catalog). **Proposed:** `baori-attacks`, an OCI artifact per Baori minor next to the docs bundle, signed, with a rising serial and an expiry, the same rules as the docs bundle (I10).
3. **Erase on the server (I21). Closed 26 November 2026 (owner-delegated ruling):** a signed erase. The erase request has its own schema (`erase-request.json`, payload type `erase-request`) and the signature is the authentication, as with source upload and policies; a test key may erase on test environments, production needs a presence key. The server half is built in I21. The question as first asked: how the laptop authenticates the erase request to the runtime. **Proposed:** the same way as source upload and policies: the erase request is signed by a key in the current trust policy and the signature is the authentication. A test key may erase on test environments; production needs a presence key (Touch ID).
4. **Launch-path schemas (I1). Closed 25 November 2026 (owner-delegated ruling):** the eight schemas Egret's screens read (`connections`, `connector`, `approvers`, `controls`, `models`, `tools`, `usage`, `verified`) stay `internal` at launch. A 24-month promise costs maintenance on each one; promoting a schema later is additive; Egret pins them by version; and a smaller published surface is less to secure.
5. **Baori state (I1, I2). Closed 25 November 2026 (owner-delegated ruling):** confirmed. The C1b state file is published, because a higher plugin reads it in session one (Egret's plugin since AF-D80; it was `baseplate`).
6. **Keep-awake:** step 4 of the journey requests keep-awake during the build. Which product requests it: Paqad's lane or Baori's plugin? **Proposed:** Paqad's lane, because Paqad owns the long build, its checkpoints and auto-resume; Baori only shows it in the band.
7. **Plugin names and folder (I11):** the plugin repo names and the source folder are proposed, not ruled. **Proposed:** keep them as written in I11 (`plugins/baori/`, `baori-ai/baori-claude-plugin`, `baori-ai/baori-codex-plugin`); they mirror Paqad's working pattern.
8. **Local MCP tools (I10):** the tool list is proposed. **Proposed:** the I10 list plus the tools AF-D77 and AF-D79 need: environments (read and change the environments file, I23), run log (I24) and the actions behind the band's buttons (I12).
9. **From the design's open list:** a fallback if the Claude Code mod API or the plugin marketplace changes (text from a `SessionStart` hook); what a person keeps when leaving partway up the ladder; vocabulary with several meanings ("lane", "plan", "receipt", "journey", "connector", "marketplace"); the production approval statement as its own schema (**closed 26 November 2026, owner-delegated ruling:** it is `approval-statement.json`, published 1.0.0, payload type `approval-statement`, checked by the connector as in C10 rule 14); the conversion risk that Free may fully serve the first buyer. **Proposed:** the fallback is text from a `SessionStart` hook; a person leaving partway keeps everything on their own laptop and server; the words of section 2 are the vocabulary; the production approval statement becomes its own schema in I2 (its shape is C10 rule 14); the Free conversion risk is measured after launch, not designed around now.

## 7. External dependencies (tracked here, built elsewhere)

| Dependency                                   | Owner repository                            | What Baori needs from it                                                                                                           | Needed by         |
| -------------------------------------------- | ------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- | ----------------- |
| The `eliyce` marketplace                     | `Eliyce/plugins` (to create)                | Baori's entry for Claude Code and Codex, updated only by Baori's release                                                           | I11               |
| Homebrew formula                             | `Eliyce/homebrew-tap` (to create)           | `brew install` of the Baori CLI (AF-D7)                                                                                            | the Homebrew door |
| Hosted Baori MCP, docs API, catalog (C3, C4) | `baori-docs` (Laravel, private)             | Live docs and the catalog; session one never calls it                                                                              | after launch      |
| Egret's client and local MCP                 | `egret-cli` (to create; npm `@baori/egret`) | Sign-in, `.egret/link.json`, enrolment, the signing helpers, the hand-over of the release bundle to intake, the source upload call | I15 to I19        |
| Egret's intake, desired state, approvals     | `baori-ai/egret`                            | C2 intake of the release bundle; C9 desired state naming the digest; the signed production approval page                           | I15, I19          |
| Paqad: the estimate before a full lane       | `Eliyce/paqad-ai`                           | An estimate recorded in Paqad's read surface for Baori's band to show                                                              | I12               |
| Paqad: checkpoints and auto-resume           | `Eliyce/paqad-ai`                           | A paused full lane resumes by itself; its resume time recorded                                                                     | I12               |
| Paqad: heartbeat with a process id           | `Eliyce/paqad-ai`                           | A crashed Paqad session stops looking alive                                                                                        | I12               |
| Paqad: documented read surface               | `Eliyce/paqad-ai`                           | The `paqad.hud/N` snapshot, the `.live` heartbeat and the ledger documented as versioned, with the schema in Paqad's repo (AF-D70) | I12, I14          |
| The npm release pipeline                     | `baori-ai/baori` (Phase E, last)            | Public `baori` and `@baori/*` packages; the plugin publishing job rides on it                                                      | I11               |

---

## 8. The user journey

The canonical journey is the research blueprint "the first session" (`notes/first-10-minutes.md`, v6). Here it is in Baori's terms, with the item that makes each step true.

| Step | The person                                                                                      | What Baori does                                                                                                         | Items           |
| ---- | ----------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- | --------------- |
| 0    | Opens Claude Code in an empty folder and pastes one install line                                | The plugin installs the MCP, the hook, the band, the Paqad plugin and, when missing, the private Node 25                | I11             |
| 1    | Reads "about 15 minutes of you, then a few hours of building on its own"                        | Nothing yet                                                                                                             |                 |
| 2    | Describes the agent and one case; makes three calls: never, their limit, the shaping choice     | The scrub hook blocks structured personal data and asks about names; the case is saved, scanned                         | I7              |
| 3    | Sees their flow as draft boxes in the living view, their case at the entry                      | `create` makes the project and the draft agent by code; Paqad's files pre-made; the sandbox on; Baori's band takes over | I5, I6, I9, I12 |
| 4    | Answers at most two questions, sees one plain estimate, taps Go                                 | The case test is frozen; the band shows Paqad's estimate                                                                | I8, I12         |
| 5    | Walks away                                                                                      | Paqad's full lane builds; boxes turn solid; the band shows Working, Paused with the resume time, or Waiting on you      | I9, I12, I13    |
| 6    | Settles held calls, watches their case travel, decides in the approval card, confirms a refusal | The living view plays their case                                                                                        | I9              |
| 7    | Gets a receipt and an animated preview: the local peak                                          | The session receipt and the preview are written locally                                                                 | I14             |
| 8    | (Invited) signs in with a passkey                                                               | Nothing: Egret's client links the project; Baori's band hides                                                           | I12             |
| 9    | Connects a server                                                                               | The connector enrols with the first trust policy, checked by machine                                                    | I16             |
| 11   | Makes the release                                                                               | `baori release` writes the signed bundle; the source goes straight to the server; the server builds it                  | I15, I17, I18   |
| 12   | Tries it on staging                                                                             | The connector verifies, builds, re-derives and re-runs the made-up case and the attacks; reach holds messages           | I19, I20        |
| Prod | Promotes to production with Touch ID and a passkey                                              | The connector accepts the co-signature and the approval statement only from the current policy                          | I16, I19        |

## 9. Scenarios

Each scenario says what the person sees and what must hold. Every one is an acceptance test of the items named.

1. **A new agent from an idea (door A).** Empty folder, Claude Code, one install line, their words, Go, the local peak. Holds: zero Eliyce-hosted calls; no prompt during the build outside the grant; the band correct at every step; the case passes its frozen test. (I5 to I14)
2. **I already have an agent (door B).** After launch (design section 11). Baori's Fence level wraps it with no rewrite. Not in Phase I.
3. **A teammate clones the project (door C).** They get the code, `agent.yaml`, Paqad's committed config, the sandbox settings and the made-up case copy, but not the real case, receipts or state. Holds: every test runs on the made-up copy; the fingerprint line tells them the real case is not on this machine; the sandbox is on without the plugin. (I5, I6, I7)
4. **A host without the scrub hook** (Codex before its hooks pass trust review, Gemini CLI). Holds: Baori asks for a made-up case; no real case is saved. (I7, I10)
5. **The usage limit runs out mid-build.** Holds: Paqad pauses at the next stage checkpoint and resumes by itself at reset; Baori's band says "Paused" with the resume time; nothing is lost. (I12, External Paqad)
6. **The laptop sleeps or the build crashes.** Holds: the heartbeat expires and the band stops saying Working; on resume, Paqad continues from the last checkpoint; the band says where they stopped. (I12, I13)
7. **A check fails and cannot be fixed within its cap.** Holds: the passing core is kept, the failing part is parked with one plain sentence and an owner date; the receipt says `proven_with_parked_parts`; never "blocked". (I12, I14)
8. **The project links to Egret.** Holds: as soon as `.egret/link.json` exists, Baori's band hides and Egret's draws, with the same journey strip; Baori never calls Egret. (I12)
9. **The person erases their case.** Holds: every file naming it is removed, locally and (once live) on the server; the report says what was removed and what needs a git history rewrite. (I7, I21)
10. **Baori alone, without Egret.** Holds: `baori release` writes a verifiable bundle; `baori deploy --target server` or `--target aws` deploys a signed image with the customer's own credentials. (I15, existing B27)
11. **A staging release.** Holds: signed silently by the test key, no passkey, no dialog; live in minutes; reach limits who it can contact. (I15, I19, I20)
12. **Promotion to production.** Holds: the same digest as staging, co-signed by a production presence key, with an approval statement; nothing is rebuilt. (I19)
13. **A tampered or replayed release.** A changed byte, a key outside the policy, a digest named for another environment, an old approval statement. Holds: each is refused on the server and counted in observed state. (I3, I16, I19)
14. **The server build fails.** Holds: the previous release keeps serving; the person sees one plain sentence. (I18)
15. **A staging agent emails a real customer by mistake.** Holds: the message is held, never sent; "send it to me instead" works; Egret sees only the count. (I20)
16. **Staging hits its daily run ceiling.** Holds: a warning at 80 percent; at the ceiling "paused until midnight". (I20)
17. **Every trusted device is lost.** Holds: break glass on the server adds a new presence key, continues the chain, tells every old device, and blocks production for 72 hours. (I16)
18. **A CI pipeline releases.** Holds: on any CI system; signed keylessly (or with a test-scoped key on Bitbucket, Jenkins and the like), matched on stable ids, staging only; the source goes straight to the server; production still needs a person. (I3, I16, I22)
19. **Native Windows without a host sandbox.** Holds: one question before the build; nothing else changes. (I6)
20. **A Paqad project adds Baori later.** Holds: Baori's setup shows the one `hud.band: false` line to add, so exactly one band draws. (I12)
21. **An old project still runs `baori ship`.** Holds: for one minor version it runs `release` and points to it; it never posts. (I15)
22. **A teammate's laptop is stolen.** Holds: the thief cannot remove the other people's keys alone (two people needed); the team removes the stolen key with two signatures; a solo owner removes it with their second device. (I16)
23. **A feature branch gets its own environment.** Holds: `feature/Invoice_Bot` becomes `feature-invoice-bot`; a clash is refused; a branch can never make `production`; the environment and its keys are gone when the branch is deleted or expires. (I23)
24. **Staging fails and the AI fixes it.** Holds: the person sees the stages; the AI reads the cleaned run log through the MCP, fixes and ships again; no key appears in the log; after three failed tries in a row it stops and asks. (I24)
25. **Baori alone, with environments.** Holds: no `.egret/` folder; the environments file sets up staging and a feature environment; policies go straight to the server. (I16, I23)
26. **The reach list never reaches Egret.** Holds: Egret's database holds no email or number from any reach list; Egret's screen shows the list by asking the server live. (I4, I16)

## 10. Sources

- Eliyce's AI First design, `baori-ai/research`: `topics/001-ai-first-onboarding/design.md` (D1 to D79), `notes/first-10-minutes.md` (v6), `notes/contracts.md`, `notes/hud.md`, `notes/spikes-recommendations.md`, `notes/stress-test-v2.md`, the schema notes named in I2, and `reference/repo-map.md`.
- The owner's rulings of 25 November 2026 on the Baori requirement docs (recommendations 1 and 4 to 10, and 19), and on open points A to D of the repo map.
- This repository at `4b439f74`: `docs/requirements.md`, `docs/design/remaining-build.md`, `docs/launch-scope.md`, `packages/baori/src/cli/`, `packages/contract/`, `packages/view/src/diagram/edges.ts`, `runtime/internal/egret/`, `runtime/internal/signing/`.
