# Journey: a person enrols the key of their device and signs with it

Actor: a person with a Mac, or with Linux and a hardware key that holds a PIV key. No helper is released yet: the Mac one waits for Baori's Apple signature, and the Linux one for the person who signs it.

| Step | Where       | What happens                                                                                                                                                    | Guarded by                                                               |
| ---- | ----------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| 1    | the device  | the person installs the presence helper at its fixed place, owned by root                                                                                       | `test/presence-helper-mac.test.ts`, `test/presence-helper-linux.test.ts` |
| 2    | the device  | the person makes the key: with the helper's own command on a Mac, with the tool of the hardware key on Linux; no command of Baori makes, changes or replaces it | `test/presence-helper-mac.test.ts`                                       |
| 3    | the project | `baori key:presence` reads the public key from the helper into `.baori/trust/presence-key.pem` and prints its id, where it sits and the next command            | `packages/baori/test/presence-command.test.ts`                           |
| 4    | the project | `baori deploy --presence-key` asks the helper again where the key sits and signs the first trust policy with that written in it                                 | `packages/baori/test/cli-deploy-setup.test.ts`                           |
| 5    | the device  | for each signature the helper shows what is signed, read from the bytes, and asks for Touch ID, the password of the Mac, or the PIN and a touch                 | `test/presence-helper-mac.test.ts`, `test/presence-helper-linux.test.ts` |

## Refusals

| When                                                       | What the person reads                                     | Guarded by                                               |
| ---------------------------------------------------------- | --------------------------------------------------------- | -------------------------------------------------------- |
| the helper, or a folder it is in, can be changed by others | refused before it starts                                  | `packages/signer/test/signer-presence-installed.test.ts` |
| the person cancels, or 60 seconds pass                     | nothing is written, and the command to run again is named | `packages/baori/test/presence-command.test.ts`           |
| the helper holds no key, or the device failed              | each has its own sentence and its next step               | `packages/signer/test/signer-presence-installed.test.ts` |
| the key is in software                                     | refused for enrolment, in the policy and for a signature  | `packages/signer/test/signer-presence-installed.test.ts` |
| the file holds another key already                         | it is never written over                                  | `packages/baori/test/presence-command.test.ts`           |

Baori cannot check where a key sits: the word of the helper is what the policy records. Not proved: a signature by a real Secure Enclave, a real touch and a real hardware key. The commands are on [the command line page](../../modules/framework/features/cli/api.md).
