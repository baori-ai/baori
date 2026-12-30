/**
 * The refusals of the signers: one constructor per code, no key and no key path in a sentence. A caller that has its
 * own error type (the CLI's BuildError) maps a SignerRefusal by its code and message.
 */

/** A refusal of a signer: a stable code and a sentence that says the fix. */
export class SignerRefusal extends Error {
  override readonly name = 'SignerRefusal'
  readonly code: string

  constructor(code: string, message: string) {
    super(message)
    this.code = code
  }
}

const helperFix =
  'Check that the Baori presence helper is installed and up to date, then sign again.'

export function signerKeyInProject(): SignerRefusal {
  return new SignerRefusal(
    'signer-key-in-project',
    'The test key would sit inside the project folder, where git could commit it. Set XDG_CONFIG_HOME to a folder outside the project, then sign again.',
  )
}

export function signerKeyPermissions(): SignerRefusal {
  return new SignerRefusal(
    'signer-key-permissions',
    'The test key file can be read by others. Make it readable by you only (chmod 600, folder 700), then sign again.',
  )
}

export function signerKeySymlink(): SignerRefusal {
  return new SignerRefusal(
    'signer-key-symlink',
    'The test key file is a symbolic link. Replace the link with the key file itself, or remove it to make a new test key, then sign again.',
  )
}

export function signerStrictTestKey(): SignerRefusal {
  return new SignerRefusal(
    'signer-strict-test-key',
    'A strict release cannot be signed with the test key. Sign with --sign strict through the Baori presence helper, or release with --sign test for a test environment.',
  )
}

export function signerHelperMissing(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-missing',
    'The Baori presence helper is not installed. Install it at its fixed location, or set BAORI_PRESENCE_HELPER to its absolute path outside the project.',
  )
}

/** A helper at the fixed location that others than the system's administrator can change is never started. */
export function signerHelperUnsafe(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-unsafe',
    'The installed Baori presence helper, or a folder it is in, can be changed by someone other than the administrator of this computer, so Baori did not start it. Install it again with the Baori installer, then run the command again.',
  )
}

/** Enrolment reads the installed helper only, so a variable cannot make another program answer for it. */
export function signerHelperVariable(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-variable',
    'BAORI_PRESENCE_HELPER is set, and a presence key is enrolled from the installed helper only. Run baori key:presence again after you unset BAORI_PRESENCE_HELPER.',
  )
}

export function signerHelperNoKey(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-no-key',
    'The presence helper does not hold this key. Run baori key:presence to see how to make and enrol the key of this device, then sign again.',
  )
}

export function signerHelperDeviceFailed(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-device-failed',
    'The device with your presence key did not answer. Check the device, unlock it or connect it again, on Linux in a desktop session where the PIN can be asked, then try again.',
  )
}

/** A test build keeps its key in software, so its answer proves no person was there. */
export function signerHelperTestBuild(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-test-build',
    'This presence helper is a test build with a software key, and a real presence key is needed. Install the released Baori presence helper, then run the command again.',
  )
}

export function signerHelperExit(exitCode: number): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-exit',
    `The presence helper stopped with exit code ${String(exitCode)}. ${helperFix}`,
  )
}

export function signerHelperTimeout(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-timeout',
    'The presence helper waited 60 seconds without your confirmation. Sign again and confirm on your device when it asks.',
  )
}

export function signerHelperReply(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-reply',
    `The presence helper gave a reply Baori cannot read. ${helperFix}`,
  )
}

export function signerHelperKeyMismatch(): SignerRefusal {
  return new SignerRefusal(
    'signer-helper-key-mismatch',
    `The presence helper signed with another key than the one asked for. Pick the key named in your trust policy in the helper. ${helperFix}`,
  )
}

export function signerCancelled(): SignerRefusal {
  return new SignerRefusal(
    'signer-cancelled',
    'You cancelled the signature, so nothing was signed or written. Run the command again when you want to sign.',
  )
}

const again = 'then run baori release again.'

export function releaseNoTrustPolicy(): SignerRefusal {
  return new SignerRefusal(
    'release-no-trust-policy',
    `There is no trust policy at .baori/trust/trust-policy.json, so the release cannot name the policy it is signed under. Link this project with Egret's client, which writes it, ${again}`,
  )
}

export function releaseInputBroken(file: string, reason: string): SignerRefusal {
  return new SignerRefusal(
    'release-input-broken',
    `${file} cannot be read: ${reason}. Restore or rewrite ${file}, ${again}`,
  )
}
