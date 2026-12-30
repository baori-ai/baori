# @baori/contract

The Baori contract: JSON Schemas for the plan, `agent.yaml`, the event stream and the entries document, with generated types and validators. Everything in Baori meets here.

## Install

Inside this repository, installing at the root links it into every workspace:

```sh
npm install
```

Outside this repository, each Baori release from 0.1.2 on publishes it to npm as `@baori/contract` with provenance from
a `v<version>` tag, at the 0.x version of that release (`npm install @baori/contract`). The files here stay at 1.0.0, and
until the freeze the npm copy carries no promise to stay compatible. A `contract-v<version>` tag also carries the versioned tarballs, pinned by version and
sha256 in `pins.json` (`npm run contract:pack`), as an OCI artifact on GHCR. `@baori/contract/signing` signs and checks
DSSE envelopes (ECDSA P-256, RSA-2048 under a declared scheme, offline keyless Sigstore) and refuses a compact JWS with
`jws-refused`; `reader/` holds the open reader schemas. The connector-protocol schemas
live in `schema/protocol/` and the conformance kit in `conformance/`.

`@baori/contract/mcp-standard` is the MCP tool standard (`rules.json`, `tool-names.json`, `output-schemas.json` and the checks that read them). The standard now comes from the contract package, so a product that pins the contract tarball gets it with the signer and the schemas. `@baori/mcp` imports it. The server set-up for a caller outside this repository is `baori/deploy`, in the `baori` package.

A producer checks what it writes with the strict writer schema; a consumer reads with the reader schema, so a document
from a newer minor version (an added field, an added open value) still reads. The connector and Egret read every
connector-protocol document (desired state, sync reply, observed state and the rest) with `reader/protocol/<name>.json`,
never with `schema/protocol/<name>.json`; in TypeScript that is `readProtocol(name, value)`:

```ts
import { readProtocol } from '@baori/contract'

export function readSyncReply(body: string): unknown {
  const read = readProtocol('sync-reply', JSON.parse(body))
  if (!read.ok) throw new Error(read.problems.map((problem) => problem.message).join('; '))
  return read.value
}
```

## Versions and the published set

Every schema file under `schema/`, `schema/protocol/` included, carries `x-baori-contract-version` and has a row in
`schema-versions.json` with its version, the sha256 of its bytes and a mark, `published` or `internal`.

Baori is not live yet, so every contract changes in place at 1.0.0 until launch (AF-D164). While `PRE_LAUNCH` is on,
`test/schema-version-guard.test.ts` fails when a schema carries any version other than 1.0.0, when its bytes change
and its sha256 is not recorded, when a schema has no row and when a row has no mark. Change the 1.0.0 schema, then
record the new sha256. Until launch Egret pins release candidates `contract-v1.0.0-rc.N`, N rising from 1, each cut
from `main` with the `@baori/contract`, `@baori/signer`, `@baori/tokens` and `@baori/view` tarballs and their sha256. At launch the final
`contract-v1.0.0` is cut from the last candidate and `PRE_LAUNCH` is turned off; the guard fails while the tag exists
and the switch is still on. From then on a change raises the version.

The published set is the contract other products depend on:

- all ten schemas under `schema/protocol/`, `egret-statement`, `key-rotation` and `trusted-root` included
- `signin`, `plan`, `agent`, `events`, `entries`, `keys`, `connector`
- `common`, `release`, `trust-policy`, `people-document`, `source-upload`
- the store agent `licence` (I34, AF-D169), signed by each store agent's own Eliyce licence key
- `approval-statement`, `policy-upload`
- the settings of an agent: `code-settings` (the settings table and a code version's settings) and `config-version`,
  with its road `config-upload`
- the crypto suite: `crypto/crypto-suite` and the schema it is checked against, `crypto/crypto-suite.schema`
- the sealed-value format: [`crypto/sealed-format.md`](crypto/sealed-format.md). See [the crypto suite page](../../docs/modules/contract/features/crypto-suite/technical.md)
- enrolment: `enrol-request`, with the server's origin and name
- the location gate: `location-request` and its route `location-upload`
- the operations of the location gate: `gate-request` and its route `gate-upload`
- the unfinished runs of each release: `pinned-runs`
- the slice policy of the runtime image: `slice-policy`
- the runtime road: `desired-upload`, `trusted-root-upload`, `people-upload`, `rollback-request`, `view-link`,
  `pull-request`, `run-log-read` and its answer `run-log`

The who-may-call-whom list is no longer a C9 document: it is the `calls` block of the trust policy.

Every other schema is internal and may change without notice, `state` (I13.1, AF-D128: only the bundle reads it, in
the same build), `case`, `receipt`, the Phase I `environments`, `erase-receipt` and `draft`, the eight Egret screen schemas and
the laptop files of the Egret chain (`case-test`, `attack-library`, `signer-helper`, `project`, `people-map`,
`erase-request`) included, and so are the vendor and protocol list (`crypto/vendor-schemes` and its schema, every
place a vendor or protocol fixes the algorithm, with a reason) and the crypto report (`crypto/crypto-report.schema`,
the shape `baori crypto` and the Crypto page read from `GET /api/crypto`). The reader schemas under `reader/` are generated from the writer schemas and have no rows of their own.

The internal set stays internal, and no schema is added to the published set by the Egret asks build. The rulings: `case`,
`receipt` and the eight Egret screen schemas (25 November 2026, question 4); `state` (AF-D128); `connector` is published
(AF-D121). The `egret.audit.batch.v1` block of `sync-reply` was copied from Egret's `AuditBatch::toArray` at commit
`egret@d33f3503`; that commit is the pin to compare against when Egret's batch changes. The sync schemas stay at 1.0.0
with new sha256 rows (PRE_LAUNCH, AF-D164).

The 24-month promise starts at launch: from then on a published schema is supported for at least 24 months after a
later major version replaces it. Its `$id` names the major version: `https://baori.ai/schema/<name>/v<major>.json`, so
`common/v1.json` and `common/v2.json` live side by side while both are supported.

## Settings and config versions

A release is a code version plus a config version, and either can change on its own. A Setting here is a config
version setting: a value Egret sets per agent and environment without a code deploy. The learning settings of
`learning-settings.json` are not in this table.

- `schema/code-settings.json` holds the settings table in `$defs.settingTable` (generated as `settingTableData`): each
  setting defined once, with its key, type, unit, inclusive enforced bounds, owning layer, target and change rule. A
  declaration without a change rule or bounds is refused by the schema. The document itself is a code version's
  settings: the agent, the release digest, each declared setting with its starting value and the candidate hosts.
- `schema/config-version.json` is the config version: agent, environment, the release digest it was made for, an id,
  a sequence from 1 and `previous`, the SHA-256 of the previous version's signed payload bytes (the exact bytes inside
  its envelope, not the envelope and not a re-serialised object), absent at sequence 1. Values are in full, keyed by
  setting key and target; they name roles and channels, never people, addresses or secrets, and never carry a change
  class, a fits flag or a confirmation. It is signed with payload type `application/vnd.baori.config-version.v1+json`.
- `common.json` holds the shared shapes both use: `settingKey`, `settingType`, `settingValue`, `role` and `host`.

The functions over them are pure: `settingTable`, `declarationOf`, `valueProblem`, `classifyChange`,
`classifyConfigChange`, `checkCodeSettings`, `readCodeSettings`, `checkConfigVersion`, `readConfigVersion`,
`codeSettingsOf`, `fitOf`, `signConfigVersion` and `verifyConfigVersion`. Verifying a config version checks its
signature, payload type and schema; it is not acceptance and does not stop a replay or an out-of-order version. The
desired and observed state field `config_version` still carries the `release_id` and is not a config version id until
the config version road switches it to the config version digest.

The classify and fit pairs a Go port can read are published data under the `./conformance/*` export:
`conformance/settings-classify/cases.json` and `conformance/settings-fit/cases.json`. The config version fail
fixtures include a negative sequence, a malformed `previous`, and a document carrying a change class, a fits flag or a
confirmation.

## The runtime routes

Every route is served by the connector on the customer's own server, on the same HTTPS address as the guard and
path-routed, never through the guard and never by Egret or Eliyce. None takes a token or a password: the signatures
are the authentication. Each refusal body is `{code, sentence}`, and the sentence says the fix.

| Route                                                | Schema                            | Body limit               | Refusal codes                                                                                                                                                                                                                                                                                                                |
| ---------------------------------------------------- | --------------------------------- | ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PUT /_baori/v1/policies/{digest}`                   | `schema/policy-upload.json`       | 262144 bytes (256 KiB)   | 400 `digest-mismatch`, `bad-bundle`, `wrong-media-type`; 403 `signer-not-trusted`; 409 `chain-refused`; 413 `body-too-large`; 429 `too-many-uploads`                                                                                                                                                                         |
| `PUT /_baori/v1/sources/{source_digest}`             | `schema/source-upload.json`       | 2147483648 bytes (2 GiB) | 400 `digest-mismatch`, `bad-bundle`, `wrong-media-type`; 403 `signer-not-trusted`; 413 `body-too-large`; 429 `too-many-uploads`                                                                                                                                                                                              |
| `PUT /_baori/v1/environments/{environment}/desired`  | `schema/desired-upload.json`      | 1048576 bytes (1 MiB)    | 400 `bad-bundle`, `wrong-media-type`; 403 `signer-not-trusted`, `desired-outside-policy`, `key-paused-removal`; 409 `desired-other-environment`, `desired-other-server`, `desired-other-location`, `desired-old-sequence`, `plan-limit-environments`, `desired-release-pulled`; 413 `body-too-large`; 429 `too-many-uploads` |
| `PUT /_baori/v1/trusted-roots/{digest}`              | `schema/trusted-root-upload.json` | 1048576 bytes (1 MiB)    | 400 `digest-mismatch`, `bad-bundle`, `wrong-media-type`; 409 `root-lower-serial`, `root-expired`, `root-not-chained`; 413 `body-too-large`; 429 `too-many-uploads`                                                                                                                                                           |
| `PUT /_baori/v1/people/{digest}`                     | `schema/people-upload.json`       | 65536 bytes (64 KiB)     | 400 `digest-mismatch`, `bad-bundle`, `wrong-media-type`; 403 `signer-not-trusted`; 409 `people-not-in-policy`; 413 `body-too-large`; 429 `too-many-uploads`                                                                                                                                                                  |
| `PUT /_baori/v1/environments/{environment}/rollback` | `schema/rollback-request.json`    | 65536 bytes (64 KiB)     | `bad-bundle`, `wrong-media-type`, `rollback-not-person`, `rollback-old-sequence`, `rollback-stale`, `rollback-policy-changed`, `rollback-not-approved`, `rollback-target-pulled`, `rollback-expired`, `rollback-not-serving`, `body-too-large`, `too-many-uploads`                                                           |
| `POST /_baori/v1/view`                               | `schema/view-link.json`           | 16384 bytes (16 KiB)     | `view-link-used`, `view-link-expired`, `view-link-in-query`, `view-person-not-in-policy`, `view-link-bad`, `view-link-purpose-retired`, `passkey-refused`, `too-many-uploads`                                                                                                                                                |
| `PUT /_baori/v1/releases/{digest}/pull`              | `schema/pull-request.json`        | 65536 bytes (64 KiB)     | `bad-bundle`, `wrong-media-type`, `pull-not-person`, `pull-unknown-release`, `pull-serving-release`, `pull-expired`, `pull-policy-changed`, `pull-not-serving`, `body-too-large`, `too-many-uploads`                                                                                                                         |
| `POST /_baori/v1/environments/{environment}/run-log` | `schema/run-log-read.json`        | 65536 bytes (64 KiB)     | `bad-bundle`, `wrong-media-type`, `run-log-unsigned`, `run-log-not-allowed`, `run-log-expired`, `run-log-replay`, `body-too-large`, `too-many-uploads`                                                                                                                                                                       |

A rollback request, a pull request and a run log read each carry `issued_at` and `expires_at`. The server refuses one
whose `expires_at` is more than 300 seconds after `issued_at`, or already past, with 5 seconds of clock skew. A rollback
and a pull also bind to the release serving when the person signed (`serving_release_digest`) and to the policy in
force; a rollback's `sequence` stays the single-use rollback counter of its environment. A run log answer keeps a
service answer only in a test environment, as outside text of at most 2048 characters.

## Trust policy upload

`schema/policy-upload.json` is the OpenAPI 3.1 contract for `PUT /_baori/v1/policies/{digest}`. The path digest is
sha256 of the exact policy payload bytes, checked before any storage lookup. The body is the policy's Sigstore bundle
(`application/vnd.dev.sigstore.bundle.v0.3+json`). A 409 refusal carries the C10 chain code in `chain_code`.

## Signing with a Signer

`@baori/contract/signing` holds the signer contract: a `Signer` has a `keyid`, a `scheme`, whether it needs the person
`presence`, and `sign(pae)`. `signEnvelopeWith(payloadType, payload, signers)` makes one DSSE envelope with one
signature per signer, and `dsseBundleOf` and `envelopeOfBundle` write and read it as a Sigstore bundle v0.3 with a
public-key hint. Release code depends only on this contract, never on a key file or key bytes.

## Source upload

`schema/source-upload.json` is the OpenAPI 3.1 contract for `PUT /_baori/v1/sources/{source_digest}`, served by the
customer's runtime. The path parameter is a common `digest`. The request body declares its maximum size in
`x-baori-max-body-bytes` (2147483648 bytes, 2 GiB), and each refusal response lists the codes it answers with in
`x-baori-refusals`: `digest-mismatch`, `bad-bundle` and `wrong-media-type` on 400, `signer-not-trusted` on 403,
`body-too-large` on 413 and `too-many-uploads` on 429.

## Example

```ts
import { checkPlan, explain } from '@baori/contract'

const result = checkPlan(JSON.parse(text))
if (!result.ok) throw new Error(explain(result.problems))
```

## Docs

See [the contract module](../../docs/modules/contract/index/summary.md).
