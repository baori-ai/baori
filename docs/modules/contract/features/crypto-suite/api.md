# The crypto suite: API

| Surface                                      | Kind    | Purpose                                                                                               |
| -------------------------------------------- | ------- | ----------------------------------------------------------------------------------------------------- |
| `packages/contract/crypto/crypto-suite.json` | data    | The suite: version `2026.12`, floor, each job's algorithm, `spare: null`, `stillAccepted`, `rotation` |
| `crypto/crypto-suite.schema.json`            | schema  | What the suite file is checked against                                                                |
| `crypto/vendor-schemes.json` and its schema  | data    | Every vendor or protocol use with a fixed algorithm, with a reason                                    |
| `crypto/crypto-report.schema.json`           | schema  | The report `GET /api/crypto` returns, read by `baori crypto` and the Crypto page                      |
| `crypto/sealed-format.md`                    | format  | The bytes of a sealed value                                                                           |
| `crypto` in `baori.config.ts`                | setting | A stricter floor or key change period; a weaker value fails the build                                 |
