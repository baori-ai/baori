# The pinnable contract

**State:** built (Part 3). **Proven by:** `packages/contract/test/schema-version-guard.test.ts`,
`packages/contract/test/pack.test.ts`, `packages/contract/test/conformance.test.ts`,
`runtime/internal/egret/conformance/conformance_test.go`, `test/contract-pack-workflow.test.ts`,
`packages/tokens/test/contrast.test.ts` and `test/brand-tokens.test.ts`.

Egret pins the contract by version and sha256, from the tarballs on the `contract-v<version>` release. From
0.2.0 on, each Baori release also publishes the contract, the view and the tokens to npm, at its own 0.x version, so
that `npm install baori` works
(D-01MABKQGPW1RTA2VVQVWE5WPR2). Until the freeze the npm copy carries no promise to stay compatible.

## Schema versions

The five schemas Egret reads, `plan.json`, `agent.json`, `events.json`, `entries.json` and `keys.json`, each carry a
semver `x-baori-contract-version` annotation. `packages/contract/schema-versions.json` records each one's version and
the sha256 of its bytes; `schemaVersions` and `versionProblems` are exported. The guard test fails, naming the schema,
when a schema's bytes change and its version does not, when a version is bumped with no new hash, and when a version
goes back. Against the base branch it reads `schema-versions.json` at the merge base with `origin/main`.

The Go checker in `runtime/internal/schema` and the strict Ajv both read the annotation as a known keyword.

## The event reference shape

`events.json` defines `$defs/reference`, a closed `{href, bytes, sha256, mediaType}`, and every event may carry it as
`ref`. An event body over 8192 bytes travels as a reference, and an event carrying `ref` carries no inline large
value. `href` is `/api/runs/{runId}/refs/{sha256}`.

## The connector-protocol schemas

`packages/contract/schema/protocol/` holds ten closed schemas at 1.0.0, each with `contract_version` const `"1"`:
`desired-state`, `permission-snapshot`, `sync-call`, `sync-reply`, `observed-state`, `identity-statement`,
`confirmation`, `calls-list`, `key-rotation` and `trusted-root`. Every signed document is a DSSE envelope with its own
payload type, verified before its payload is parsed, and carries its freshness inside the signed bytes: `issued_at`
and `expires_at` in UTC, a `nonce` and a rising `sequence` (from `common.json`). The old `iat`, `exp`, `nbf` and `seq`
are retired. `protocolSchemas` exports them.

`TestGoTypesMatchProtocolSchemas` reads the Go types of `egret`, `egret/observe`, `callers/egret`, `callers/stepup`
and `peers` and fails when no struct has exactly a schema object's fields; the egret values also round trip through
the schema samples in `packages/contract/conformance/samples/`.

## The conformance kit

`packages/contract/conformance/kit.json` is the C9 kit on DSSE: pinned key entries, a clock in UTC, the last sequence,
the nonces seen and twelve desired-state cases signed with the committed test keys (valid, wrong key, wrong signature,
changed bytes, wrong payload type, a compact JWS, document shape, off-list action, outside the window, a lifetime over
an hour, older document and replay). The TS runner (`@baori/contract/conformance`, async `verdictOf`) and the Go runner
(`runtime/internal/egret/conformance`, `Runner.Check`) check, in this order, the signature and payload type under the
pinned keys alone, the closed schema with its closed list of actions, the window (60 seconds of clock difference, one
hour at most), the nonce and the sequence, and give every case the same verdict, code and class: accept, or refuse
with the class `signature`, `document`, `action` or `replay`. The JWS case holds its input as `input_parts`, so no line
of the kit reads as a token to the secret scan; `inputOf` and `Case.Raw` join them (D-01M7Z0MSJ7VSX73X9J01P2W9CN). The samples under `conformance/samples/` show the wire shape
only, so their signed documents are fake strings named as such. A sync reply may carry `calls`, the signed who-may-call-whom
list (D-01M7Z0326703SRQY3RH9CPHGEE).

## Tarballs and pins

`npm run contract:pack` (`scripts/contract-pack.mjs`) packs `@baori/contract`, `@baori/view` and `@baori/tokens`
into `dist/contract-pack/` as gzipped tars with a fixed mtime, owner and mode and sorted entries, and writes
`pins.json` with each package's version, file and sha256. Packing twice on one machine gives the same bytes; on another machine the uncompressed tar is the same. It refuses to overwrite a
file with other content, refuses a version whose `contract-v<version>` tag exists at another commit, and
`--check` compares a fresh build with `pins.json`; `--verify <tgz>` refuses a tarball whose sha256 differs from its
pin. Build the packages first (`npm run build`).

`.github/workflows/contract-pack.yml` runs on a `contract-v*` tag push only, with `contents: write` on that one job,
and attaches the tarballs and `pins.json` to the tag's release. Rule RL-720d
(`.paqad/scripts/rules/baori/contract/011-no-npm-publish.mjs`) fails the build if any workflow, script or package.json
runs `npm publish`, `pnpm publish`, `yarn publish` or `npm dist-tag`, outside `npm-release.yml`, `scripts/npm-release.mjs`
and `scripts/npm-release/`. That folder also holds the one exception, the owner's `set-up-names.mjs`: it publishes an
empty placeholder for a new name, by hand and never in CI.

## Release rules before launch

Until launch, `PRE_LAUNCH` in `packages/contract/src/pinning/schema-versions.ts` is true; scripts read it only through
`preLaunchOf` in `scripts/contract-pack/tag.mjs`. While it is true, the held packages (`HELD_PACKAGES`: `@baori/contract`,
`@baori/view` and `@baori/tokens`) stay at `1.0.0`: the Paqad chain bump (`scripts/paqad-chain/chain.mjs`) skips them,
and `npm run contract:pack` packs them at `1.0.0`. `scripts/npm-release.mjs` publishes them with every other package, at the
version of the release, which it writes only into its staged copy. The chain sets the signer's version and nothing else in it. A release candidate is cut by pushing `contract-v1.0.0-rc.<N>` on main. A failed rc number is skipped, never
reused. At the freeze every package
is published at `1.0.0`, and only the ranges on these three become `^1.0.0` (TD-01M9A886CV45RW7FADK5J85AAD).
`test/contract-release-held.test.ts` guards these rules.

## Tokens

`@baori/tokens` (`packages/tokens`) holds every token value; `packages/view/src/tokens.css` imports
`@baori/tokens/tokens.css` and holds only the font faces. Each semantic colour is written once with `light-dark()`;
`themes/light.css` and `themes/dark.css` pin one theme. Every text colour reaches 4.5 to 1 on the background and the
surface in both themes.
