# The pinnable contract: API

| Surface                                   | Kind     | Purpose                                                                                                                                                 |
| ----------------------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `npm run contract:pack`                   | command  | Packs `@baori/contract`, `@baori/view` and `@baori/tokens` into `dist/contract-pack/` with `pins.json`                                                  |
| `npm run contract:pack -- --check`        | command  | Compares a fresh build with `pins.json`                                                                                                                 |
| `npm run contract:pack -- --verify <tgz>` | command  | Refuses a tarball whose sha256 differs from its pin                                                                                                     |
| `schemaVersions`                          | value    | Each schema's `x-baori-contract-version` and sha256, from `schema-versions.json`                                                                        |
| `versionProblems`                         | function | The schemas whose bytes changed without a version bump, or whose version went back                                                                      |
| `protocolSchemas`                         | value    | The ten closed connector-protocol schemas in `schema/protocol/`, each at 1.0.0                                                                          |
| `@baori/contract/conformance` `verdictOf` | function | Async: the TS runner's verdict on a kit case's DSSE envelope: accept, or refuse with a code and the class `signature`, `document`, `action` or `replay` |
| `inputOf`                                 | function | The exact input of a kit case: its `input`, or its `input_parts` joined with dots for the compact JWS case                                              |

The Go side is `runtime/internal/egret/conformance` (`NewRunner`, `Runner.Check`, `Case.Raw`). The workflow on a `contract-v<version>` tag attaches the tarballs and `pins.json`.
