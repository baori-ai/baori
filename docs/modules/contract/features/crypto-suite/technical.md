# The crypto suite

**State:** built (swappable cryptography, change 01M99A06WQKJFJACHJSSXE0XX1), except the spare signature. **Proven by:** `test/crypto-rule-script.test.ts`, `packages/baori/test/crypto-stricter-config.test.ts` and the swap drill (`scripts/crypto-swap-drill.mjs`).

Added by change 01M99A06WQKJFJACHJSSXE0XX1, swappable cryptography, 8 December 2026.

## What it is

Baori does its cryptography through a small set of named jobs instead of calling a cipher or a signature directly. One file, `packages/contract/crypto/crypto-suite.json`, says which algorithm each job uses. To change an algorithm, you change the file and ship a new suite version; no code that asks for a job changes. A rule script (`005-crypto-through-jobs`) fails the build if code outside the crypto jobs, the vendor list or the listed test helpers calls a cipher or a signature directly.

## The jobs in suite 2026.12

| Job                | Algorithm                                                    |
| ------------------ | ------------------------------------------------------------ |
| Connections (TLS)  | TLS 1.3 or higher, key exchange X25519MLKEM768               |
| Long-lived signing | Two locks on every lasting record: ECDSA P-256 and ML-DSA-65 |
| Request signing    | One lock, ECDSA P-256, naming its key id and suite version   |
| Sealing            | AES-256-GCM, with a header naming the cipher and the key     |
| Mac and keyed hash | HMAC-SHA256                                                  |
| Key derivation     | HKDF-SHA256                                                  |
| Digest             | SHA-256                                                      |
| Spare signature    | None yet (`null`)                                            |

Go has no SLH-DSA yet, so the suite has no spare signature: `spare` is `null`, and `baori crypto` and the Crypto page say "no spare yet". The spare signature stays open until Go ships SLH-DSA.

## Versions and the floor

Every suite has a version (`2026.12`) and a floor, the oldest version a Baori server still accepts from another. The floor is always the receiving server's own; a sender cannot lower it. A message from a server below the floor is refused in one sentence that names both versions and says to update the older server. A change to the suite folder bumps a schema version in CI, so a suite change is never silent.

## Still accepted, with an end date

`stillAccepted` lists an older algorithm that may still be read, each with an end date. Suite 2026.12 has one entry: sealed values written before this change without a header (`aes-256-gcm-untagged`) open until 2027-06-30 and are sealed again with a header when they are read. `baori doctor` warns 30 days before an end date, and CI fails once the date has passed.

## Stricter settings

A project may set a stricter setting under `crypto` in `baori.config.ts`: a higher floor, a shorter key change period. A weaker setting (a lower floor, a removed job, an algorithm outside the suite, the second lock turned off, TLS below 1.3, another key exchange, a longer key period, or a new still-accepted entry) fails the build in one sentence that names the line and the allowed values.

## Vendors and protocols

`vendor-schemes.json` lists every place where a vendor or a protocol fixes the algorithm (webhook signatures, OIDC and JWKS, AWS SigV4, WebAuthn, the Sigstore root, customer-held keys), each with a reason. Only listed entries are allowed.

## Where it is

- `packages/contract/crypto/`: the suite, its schema, the vendor list, the report schema read by `baori crypto` and the Crypto page, and [the sealed-value format](../../../../../packages/contract/crypto/sealed-format.md).
- The Go jobs are described in [the crypto jobs page](../../../guard/features/cryptojob/technical.md).
