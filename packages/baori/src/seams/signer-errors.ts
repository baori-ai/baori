/** The refusals of the laptop's signers and of policy:send: one constructor per code, no key and no key path in a sentence. */
import { BuildError } from '../errors/BuildError.js'
import type { EgretChainCode } from './errors.js'

function refusal(code: EgretChainCode): (sentence: string) => BuildError {
  return (sentence) => new BuildError(code, sentence)
}

const helperFix =
  'Check that the Baori presence helper is installed and up to date, then sign again.'

export function signerKeyInProject(): BuildError {
  return refusal('signer-key-in-project')(
    'The test key would sit inside the project folder, where git could commit it. Set XDG_CONFIG_HOME to a folder outside the project, then sign again.',
  )
}

export function signerKeyPermissions(): BuildError {
  return refusal('signer-key-permissions')(
    'The test key file can be read by others. Make it readable by you only (chmod 600, folder 700), then sign again.',
  )
}

export function signerKeySymlink(): BuildError {
  return refusal('signer-key-symlink')(
    'The test key file is a symbolic link. Replace the link with the key file itself, or remove it to make a new test key, then sign again.',
  )
}

export function signerStrictTestKey(): BuildError {
  return refusal('signer-strict-test-key')(
    'A strict release cannot be signed with the test key. Sign with --sign strict through the Baori presence helper, or release with --sign test for a test environment.',
  )
}

export function signerHelperMissing(): BuildError {
  return refusal('signer-helper-missing')(
    'The Baori presence helper is not installed. Install it at its fixed location, or set BAORI_PRESENCE_HELPER to its absolute path outside the project.',
  )
}

export function signerHelperUnsafe(): BuildError {
  return refusal('signer-helper-unsafe')(
    'The installed Baori presence helper, or a folder it is in, can be changed by someone other than the administrator of this computer, so Baori did not start it. Install it again with the Baori installer, then run the command again.',
  )
}

export function signerHelperVariable(): BuildError {
  return refusal('signer-helper-variable')(
    'BAORI_PRESENCE_HELPER is set, and a presence key is enrolled from the installed helper only. Run baori key:presence again after you unset BAORI_PRESENCE_HELPER.',
  )
}

export function signerHelperNoKey(): BuildError {
  return refusal('signer-helper-no-key')(
    'The presence helper does not hold this key. Run baori key:presence to see how to make and enrol the key of this device, then sign again.',
  )
}

export function signerHelperDeviceFailed(): BuildError {
  return refusal('signer-helper-device-failed')(
    'The device with your presence key did not answer. Check the device, unlock it or connect it again, on Linux in a desktop session where the PIN can be asked, then try again.',
  )
}

export function signerHelperTestBuild(): BuildError {
  return refusal('signer-helper-test-build')(
    'This presence helper is a test build with a software key, and a real presence key is needed. Install the released Baori presence helper, then run the command again.',
  )
}

export function signerHelperExit(exitCode: number): BuildError {
  return refusal('signer-helper-exit')(
    `The presence helper stopped with exit code ${String(exitCode)}. ${helperFix}`,
  )
}

export function signerHelperTimeout(): BuildError {
  return refusal('signer-helper-timeout')(
    'The presence helper waited 60 seconds without your confirmation. Sign again and confirm on your device when it asks.',
  )
}

export function signerHelperReply(): BuildError {
  return refusal('signer-helper-reply')(
    `The presence helper gave a reply Baori cannot read. ${helperFix}`,
  )
}

export function signerHelperKeyMismatch(): BuildError {
  return refusal('signer-helper-key-mismatch')(
    `The presence helper signed with another key than the one asked for. Pick the key named in your trust policy in the helper. ${helperFix}`,
  )
}

export function signerCancelled(): BuildError {
  return refusal('signer-cancelled')(
    'You cancelled the signature, so nothing was signed or written. Run the command again when you want to sign.',
  )
}

export function policySendCi(): BuildError {
  return refusal('policy-send-ci')(
    'baori policy:send does not run in CI: a trust policy is sent by a person. Run it from your own machine.',
  )
}

export function policySendInsecure(address: string): BuildError {
  return refusal('policy-send-insecure')(
    `${address} is not https. Pass the runtime address as https://, or a loopback address for a local test.`,
  )
}

/** The server refused the policy; its own code and sentence say why and what to fix. */
export function policySendRefused(code: string, sentence: string): BuildError {
  return refusal('policy-send-refused')(
    `The runtime refused the trust policy with ${code}: ${sentence} Fix that, then run baori policy:send again.`,
  )
}
