# Presence helpers

A presence helper signs for a person who is there. Baori starts it, writes one request line and reads one reply line; the key never leaves the device. The protocol is the contract `signer-helper` in [packages/contract](../../packages/contract/README.md), and `@baori/signer` checks every signature against the enrolled key and the exact bytes.

| System            | Folder                                    | Key                                                    | What the person does                                    |
| ----------------- | ----------------------------------------- | ------------------------------------------------------ | ------------------------------------------------------- |
| macOS 13 or later | `mac`, in Swift on Apple's own frameworks | P-256 in the Secure Enclave                            | Touch ID or the password of the Mac, for each signature |
| Linux             | `linux`, in Go through PKCS#11            | P-256 in the PIV signature slot (9c) of a hardware key | The PIN in a window and a touch, for each signature     |

**State:** the source is here and tested with a software key. No helper is released: a release needs a test on real devices, and on a Mac Baori's Apple Developer ID, which only the owner can do.

## Install and make a key on a Mac

The installer puts the helper at `/Library/Application Support/Baori/baori-presence-helper`, owned by root, after the administrator's password. It never comes from npm or a plugin, and Baori refuses one that others can change.

1. Install the package.
2. Make the key of this Mac, once: `"/Library/Application Support/Baori/baori-presence-helper" create`. A key that is already there is never replaced.
3. Run `baori key:presence`.

The helper keeps one file, `~/Library/Application Support/Baori/presence-key`. It holds no usable key: only the Secure Enclave of this Mac can open it. Without that file the key is gone, and a new one is enrolled as another key.

## Install and make a key on Linux

You need a hardware key with PIV, the PKCS#11 library of its maker (or OpenSC) and a pinentry with a window, such as `pinentry-gnome3` or `pinentry-qt`. A key with FIDO2 only cannot sign the bytes Baori signs, and is refused.

1. Put the helper in place as root: `sudo install -D -o root -g root -m 755 baori-presence-helper /usr/lib/baori/baori-presence-helper`.
2. Name the library in `/etc/baori/presence-helper.json`, owned by root and closed to others, for example `{"library":"/usr/lib/x86_64-linux-gnu/libykcs11.so.2"}`. The library sees the PIN, so the helper refuses one that others can change.
3. Make the key once with the maker's tool, with a touch for every signature: `ykman piv keys generate --algorithm ECCP256 --pin-policy ALWAYS --touch-policy ALWAYS 9c public.pem`, then `ykman piv certificates generate --subject "CN=Baori" 9c public.pem`. The library finds the key by that certificate.
4. Run `baori key:presence`.

The PIN is asked by `/usr/bin/pinentry`, which gets the four display variables and nothing else. The PIN comes back over a pipe and is never an argument, a variable, a file or a line of a log. Where no window can open, or with one PIN try left, the helper refuses at once and asks no PIN: work in a terminal of a desktop session, or give the right PIN once in the maker's tool.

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

The helper reads the payload type and the body out of the exact bytes before it touches a key, and shows what is signed in the system's own prompt or the PIN window, with the first 12 characters of the body's sha256: `sign the Baori release 1a2b3c4d5e6f`.

## Limits

- The protocol has no attestation, so where the key sits is the helper's word.
- Another program that runs as the same person can ask the Secure Enclave to use the key too. The system then shows its prompt with that program's name and words, so read the prompt before you confirm.
- The library of Yubico tells whether a key needs a touch, and the helper refuses one that does not. Other libraries do not tell, so there the touch is what you chose when you made the key.
- A slot its library does not call hardware is not used. That too is the word of the library.
- There is no helper for Windows.

## Build and test

```sh
node scripts/presence-helper.mjs build mac --out <folder> --version <version>
node scripts/presence-helper.mjs build mac --out <folder> --test-build
node scripts/presence-helper.mjs build linux --out <folder> [--test-build]
npx tsx --test test/presence-helper-mac.test.ts test/presence-helper-linux.test.ts
```

The Linux helper is built on Linux for its own processor, with a C compiler. Its proof needs SoftHSM and is skipped without it.

The workflow `.github/workflows/presence-helpers.yml` runs the same kit on macOS and on Linux for both processors, and records the sha256 of each release build. It publishes nothing that has no right signature: Apple's notary for the Mac installer, the workflow of `main` for a Linux program. Check a downloaded Linux program with `cosign verify-blob --bundle <file>.sigstore.json --certificate-identity https://github.com/baori-ai/baori/.github/workflows/presence-helpers.yml@refs/heads/main --certificate-oidc-issuer https://token.actions.githubusercontent.com <file>`. Beside it lies `<file>.cdx.json`, the CycloneDX list of what is compiled into it.

The test build of the Mac keeps its key in a plain file, the one of Linux takes any PKCS#11 library, and each names its store `software`. Baori refuses such a key for production, and the release build does not contain that code.
