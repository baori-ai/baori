# The crypto jobs: API

| Surface                                | Kind      | Purpose                                                                                                  |
| -------------------------------------- | --------- | -------------------------------------------------------------------------------------------------------- |
| `GET /api/crypto`                      | route     | The read-only crypto report: suite, floor, jobs, keys by id, re-lock progress, agreed TLS per connection |
| `POST /api/crypto/export-keys`         | route     | Used by `baori crypto:export-keys`; needs a presence-signed statement, returns who and the key ids       |
| `baori crypto`                         | command   | Prints the crypto report                                                                                 |
| `baori crypto:export-keys <path>`      | command   | Exports the keys to a new owner-only file                                                                |
| `BAORI_RELEASE_LOCK_KEYS`              | CI secret | The release lock keys that `baori release --ci` requires                                                 |
| `.github/workflows/crypto-nightly.yml` | workflow  | The nightly swap drill and end-date check                                                                |
