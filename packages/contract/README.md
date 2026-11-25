# @baori/contract

The Baori contract: JSON Schemas for the plan, `agent.yaml`, the event stream and the entries document, with generated types and validators. Everything in Baori meets here.

## Install

Inside this repository, installing at the root links it into every workspace:

```sh
npm install
```

Outside this repository it is published to npm as `@baori/contract` with provenance from a `v<version>` tag
(`npm install @baori/contract`). A `contract-v<version>` tag also carries the versioned tarballs, pinned by version and
sha256 in `pins.json` (`npm run contract:pack`), as an OCI artifact on GHCR. `@baori/contract/signing` signs and checks
DSSE envelopes (ECDSA P-256, RSA-2048 under a declared scheme, offline keyless Sigstore) and refuses a compact JWS with
`jws-refused`; `reader/` holds the open reader schemas. The connector-protocol schemas
live in `schema/protocol/` and the conformance kit in `conformance/`.

## Versions and the published set

Every schema file under `schema/`, `schema/protocol/` included, carries `x-baori-contract-version` and has a row in
`schema-versions.json` with its version, the sha256 of its bytes and a mark, `published` or `internal`.
`test/schema-version-guard.test.ts` fails when the bytes change and the version does not, when a schema has no row and
when a row has no mark. Raise the version, then record the new sha256.

The published set is the contract other products depend on:

- all ten schemas under `schema/protocol/`, `key-rotation` and `trusted-root` included
- `signin`, `plan`, `agent`, `events`, `entries`, `keys`
- `common`, `release`, `trust-policy`, `source-upload`, `state`

Every other schema is internal and may change without notice, `case`, `receipt` and the eight Egret screen schemas
included. The reader schemas under `reader/` are generated from the writer schemas and have no rows of their own.

A published schema is supported for at least 24 months after a later major version replaces it. Its `$id` names the
major version: `https://baori.ai/schema/<name>/v<major>.json`, so `common/v1.json` and `common/v2.json` live side by
side while both are supported.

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
