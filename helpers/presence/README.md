# Presence helpers

A presence helper signs for a person who is there. Baori starts it, writes one request line and reads one reply line; the key never leaves the device. The protocol is the contract `signer-helper` in [packages/contract](../../packages/contract/README.md), and `@baori/signer` checks every signature against the enrolled key and the exact bytes.

| System            | Folder                                    | Key                         | What the person does                                    |
| ----------------- | ----------------------------------------- | --------------------------- | ------------------------------------------------------- |
| macOS 13 or later | `mac`, in Swift on Apple's own frameworks | P-256 in the Secure Enclave | Touch ID or the password of the Mac, for each signature |

**State:** the source is here and tested with a software key. No helper is released: a release needs Baori's Apple Developer ID and a test on real devices, which only the owner can do.

## Install and make a key on a Mac

The installer puts the helper at `/Library/Application Support/Baori/baori-presence-helper`, owned by root, after the administrator's password. It never comes from npm or a plugin, and Baori refuses one that others can change.

1. Install the package.
2. Make the key of this Mac, once: `"/Library/Application Support/Baori/baori-presence-helper" create`. A key that is already there is never replaced.
3. Run `baori key:presence`.

The helper keeps one file, `~/Library/Application Support/Baori/presence-key`. It holds no usable key: only the Secure Enclave of this Mac can open it. Without that file the key is gone, and a new one is enrolled as another key.

## What it answers

It ends with exit 0 every time and writes one line. A refusal has a code:

| Code              | When                                                                                     |
| ----------------- | ---------------------------------------------------------------------------------------- |
| `cancelled`       | The person cancelled                                                                     |
| `timed-out`       | Nobody confirmed within 55 seconds                                                       |
| `no-key`          | The device holds no key, or another one than asked for                                   |
| `device-failed`   | The device could not use its key                                                         |
| `bad-request`     | The line is not one request of the protocol                                              |
| `payload-refused` | The bytes are not the payload type they were announced as, or a type Baori does not sign |

The helper reads the payload type and the body out of the exact bytes before it touches a key, and shows what is signed in the system's own prompt, with the first 12 characters of the body's sha256: `sign the Baori release 1a2b3c4d5e6f`.

## Limits

- The protocol has no attestation, so where the key sits is the helper's word.
- Another program that runs as the same person can ask the Secure Enclave to use the key too. The system then shows its prompt with that program's name and words, so read the prompt before you confirm.
- There is no helper for Windows.

## Build and test

```sh
node scripts/presence-helper.mjs build mac --out <folder> --version <version>
node scripts/presence-helper.mjs build mac --out <folder> --test-build
npx tsx --test test/presence-helper-mac.test.ts
```

The test build keeps its key in a plain file and names its store `software`. Baori refuses such a key for production, and the release build does not contain that code.
