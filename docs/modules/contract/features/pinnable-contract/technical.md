# The pinnable contract

**State:** built (Part 3). **Proven by:** `packages/contract/test/schema-version-guard.test.ts`,
`packages/contract/test/pack.test.ts`, `packages/contract/test/conformance.test.ts`,
`runtime/internal/egret/conformance/conformance_test.go`, `test/contract-pack-workflow.test.ts`,
`packages/tokens/test/contrast.test.ts` and `test/brand-tokens.test.ts`.

Egret pins the contract by version and sha256. Nothing is published to the public npm registry (owner ruling, 21 Nov
2026, D-01M7WS5T4Q9PM1JPT92MCNRVFZ).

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

`packages/contract/schema/protocol/` holds eight closed schemas, each with `contract_version` const `"1"`:
`desired-state`, `permission-snapshot`, `sync-call`, `sync-reply`, `observed-state`, `identity-statement`,
`confirmation` and `calls-list`. The three signed documents read with a time window (`desired-state`,
`permission-snapshot` and `calls-list`) carry optional `exp` and `nbf` in seconds (D-01M7YV3SF65D9QYCKGJBEJYDRX,
D-01M7YVNVQY2WR18RH8DDQKZBGH). `protocolSchemas` exports them.

`TestGoTypesMatchProtocolSchemas` reads the Go types of `egret`, `egret/observe`, `callers/egret`, `callers/stepup`
and `peers` and fails when no struct has exactly a schema object's fields; the egret values also round trip through
the schema samples in `packages/contract/conformance/samples/`.

## The conformance kit

`packages/contract/conformance/kit.json` holds a pinned P-256 document key, a clock, the last applied issue time and
five signed desired-state documents: valid, wrong signature, older document, off-list action and replay. The TS runner
(`@baori/contract/conformance`, `verdictOf`) and the Go runner (`runtime/internal/egret/conformance`, `Runner.Check`)
check the signature under the pinned keys alone, the closed schema with its closed list of actions, the window and
that the document is newer than the last applied, and give every fixture the same verdict: accept, or refuse with the
class `signature`, `document`, `action` or `replay`. Each fixture holds its token as `token_parts`, the three
dot-separated parts of the compact JWS, so no line of the kit reads as a token to the secret scan; `tokenOf` and
`Case.Token` join them (D-01M7Z0MSJ7VSX73X9J01P2W9CN). The samples under `conformance/samples/` show the wire shape
only, so their signed documents are fake strings named as such. A sync reply may carry `calls`, the signed who-may-call-whom
list (D-01M7Z0326703SRQY3RH9CPHGEE).

## Tarballs and pins

`npm run contract:pack` (`scripts/contract-pack.mjs`) packs `@baori/contract`, `@baori/view` and `@baori/tokens`
into `dist/contract-pack/` as gzipped tars with a fixed mtime, owner and mode and sorted entries, and writes
`pins.json` with each package's version, file and sha256. Packing twice gives the same bytes. It refuses to overwrite a
file with other content, refuses a version whose `contract-v<version>` tag exists at another commit, and
`--check` compares a fresh build with `pins.json`; `--verify <tgz>` refuses a tarball whose sha256 differs from its
pin. Build the packages first (`npm run build`).

`.github/workflows/contract-pack.yml` runs on a `contract-v*` tag push only, with `contents: write` on that one job,
and attaches the tarballs and `pins.json` to the tag's release. Rule RL-720d
(`.paqad/scripts/rules/baori/contract/011-no-npm-publish.mjs`) fails the build if any workflow, script or package.json
runs `npm publish`, `pnpm publish`, `yarn publish` or `npm dist-tag`.

## Tokens

`@baori/tokens` (`packages/tokens`) holds every token value; `packages/view/src/tokens.css` imports
`@baori/tokens/tokens.css` and holds only the font faces. Each semantic colour is written once with `light-dark()`;
`themes/light.css` and `themes/dark.css` pin one theme. Every text colour reaches 4.5 to 1 on the background and the
surface in both themes.
