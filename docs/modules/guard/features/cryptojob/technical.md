# The crypto jobs in the guard and the connector

**State:** built (swappable cryptography, change 01M99A06WQKJFJACHJSSXE0XX1), except the spare signature. **Proven by:** the Go tests under `runtime/internal/cryptojob/`, `runtime/cmd/guard/secrets_test.go`, `test/crypto-version-go-proof.test.ts` and the swap drill.

Added by change 01M99A06WQKJFJACHJSSXE0XX1, swappable cryptography, 8 December 2026. The suite they follow is described in [the crypto suite page](../../../contract/features/crypto-suite/technical.md).

## What they do

The guard and the connector ask a job (signing, sealing, mac, keyed hash, key derivation, digest, connections) and the job uses the algorithm the suite names. Code in `runtime/internal/cryptojob/` is the only Go code that calls a cipher or a signature directly.

## Two locks on lasting records

A record meant to last, such as a release, an audit line, a saved request or a statement from the stand-in Egret, carries two signatures (two locks): ECDSA P-256 and ML-DSA-65. Both must check out; a record with one lock is refused. A person's or a customer's own key signs with the one lock their hardware allows; Baori checks it and then stores the record with its own two locks, naming the person's key. `baori crypto` counts these single-lock records. Request signatures stay one ECDSA P-256 lock and now name their key id and the suite version.

## Where keys are kept

Keys the server makes for itself live in a key store that only adds: it can add a key, announce it, read it and mark it retired, and nothing else. It has no delete.

- **Docker and self-hosted servers:** a folder with one write-once file per key, which must sit on a persistent volume. Back that volume up. The guard refuses to start if the folder is not writable or is missing a key the stored data names, and `baori doctor` warns if the folder is on the container's own layer.
- **AWS:** AWS Secrets Manager, one secret per key. The AWS driver gives a new function its folder in `BAORI_KEYS_PATH`, `baori/keys/<environment id>/`, and the environment's role may create, tag and read secrets in that folder only. With no such setting the folder is `baori/keys/<BAORI_ENVIRONMENT>/`, or `baori/keys/` when that is unset too, so an older function keeps its keys ([the AWS guide](../../../../drivers/aws.md#the-folder-of-the-servers-keys)). The role is granted `ListSecrets` on `*`, because AWS cannot limit that action to a name prefix; it returns names and tags, never values, and the code filters the results to the prefix. The role has no put, update or delete on keys. The guard refuses to start (`start-up refused`) if the folder lacks a key the re-lock record names, and says which key, which folder and what to copy. A new environment has no such record, so it starts with an empty folder.

Whole-environment teardown, which removes a throwaway environment, is a separate path on the setup role and never goes through the key store. It leaves the key folder of the environment, as no key secret carries its tags.

## Key changes and the re-lock sweep

- Server signing keys change every 90 days and memory keys every 365 days. A new key is announced 7 days before it is used, so peers learn it in time.
- After a memory key changes, a background sweep reads stored values in small batches (100 at a time, with a pause between batches), seals each again under the new key and records its progress, so it picks up where it stopped after a restart.
- The old key is retired only after a full pass finds no value still under it. Logs hold key ids, algorithms, events and counts only.

## Connections

Between Baori parts (guard, connector, peers and Egret), connections use TLS 1.3 with the X25519MLKEM768 key exchange, and every Baori listener accepts TLS 1.3 only. The caller states which kind of destination it is calling; it is never guessed from the host name. Vendor connections keep the TLS the vendor offers, which may be TLS 1.2, and Baori records what was agreed for each connection so `baori crypto` can show it. The guard refuses to start if `GODEBUG` turns off the post-quantum key exchange.

## The swap drill

The swap drill proves each job can be switched. It switches every job, one at a time, to a test-only drill driver, checks old data still opens or verifies and new data really used the drill driver, then switches back and checks the drill's data is refused. It runs in Go and in Node (`node scripts/crypto-swap-drill.mjs`) on every change in `checks.yml`, and every night in `.github/workflows/crypto-nightly.yml` together with the end-date check. The drill driver is only built with the `swapdrill` build tag, and a release build refuses it.

## Spare signature

Go has no SLH-DSA yet, so the suite has no spare signature: `spare` is `null`, and `baori crypto` and the Crypto page say "no spare yet". The spare signature stays open until Go ships SLH-DSA.
