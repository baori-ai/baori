# The pinnable contract: API

| Surface                                   | Kind     | Purpose                                                                                                      |
| ----------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------ |
| `npm run contract:pack`                   | command  | Packs `@baori/contract`, `@baori/view` and `@baori/tokens` into `dist/contract-pack/` with `pins.json`       |
| `npm run contract:pack -- --check`        | command  | Compares a fresh build with `pins.json`                                                                      |
| `npm run contract:pack -- --verify <tgz>` | command  | Refuses a tarball whose sha256 differs from its pin                                                          |
| `schemaVersions`                          | value    | Each schema's `x-baori-contract-version` and sha256, from `schema-versions.json`                             |
| `versionProblems`                         | function | The schemas whose bytes changed without a version bump, or whose version went back                           |
| `protocolSchemas`                         | value    | The eight closed connector-protocol schemas in `schema/protocol/`                                            |
| `@baori/contract/conformance` `verdictOf` | function | The TS runner's verdict on a kit fixture: accept, or refuse as `signature`, `document`, `action` or `replay` |
| `tokenOf`                                 | function | Joins a fixture's `token_parts` into its compact JWS                                                         |

The Go side is `runtime/internal/egret/conformance` (`Runner.Check`, `Case.Token`). The workflow on a `contract-v<version>` tag attaches the tarballs and `pins.json`.
