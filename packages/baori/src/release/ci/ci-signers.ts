/**
 * The signer choices of a CI release around the release run: the headless seams, which refuse a prompt, and the
 * signer of the desired state, which for CI is only the keyless session (gap 1c, FR-22).
 */
import type { ReleaseSeams } from '../../seams/release.js'
import type { SignerChoice } from '../../seams/signer.js'
import { CiIdentityMissing } from './ci-identity-missing.js'
import { refuseFromCi, withoutPrompt } from './release-ci.js'

/** The seams of a CI release: the same, with a signer choice that refuses anything that would ask the person. */
export function headless<T extends { readonly release: ReleaseSeams }>(
  flags: { readonly ci?: boolean; readonly environment: string; readonly sign: string },
  seams: T,
): T {
  if (flags.ci !== true) return seams
  refuseFromCi(flags)
  return { ...seams, release: { ...seams.release, signer: withoutPrompt(seams.release.signer) } }
}

/** What signs the desired state: for CI only the keyless session, never the stored test key; else the seam's. */
export function desiredSignerOf(
  flags: { readonly ci?: boolean },
  keyless: SignerChoice | undefined,
  seam: SignerChoice,
): SignerChoice {
  if (flags.ci !== true) return seam
  if (keyless === undefined) throw new CiIdentityMissing('this release was not signed keyless')
  return keyless
}
