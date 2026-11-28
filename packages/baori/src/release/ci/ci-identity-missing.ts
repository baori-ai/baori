/**
 * The refusal of baori release --ci to a connected server with no keyless CI identity: the desired state is signed
 * only by the keyless identity the trust policy allows, never by the stored test key, so the release stops.
 */
import type { SeamError } from '../../seams/ai-first.js'

/** The stable code of a CI release to a connected server with no keyless identity. */
const ciIdentityMissingCode = 'ci_identity_missing'

/** A CI release to a connected server found no keyless identity: no OIDC token, or none the trust policy pins. */
export class CiIdentityMissing extends Error implements SeamError {
  override readonly name = 'CiIdentityMissing'
  readonly code: string = ciIdentityMissingCode
  readonly next_step: string

  constructor(why: string) {
    const nextStep =
      'Give the job an OIDC token for Sigstore (GitHub: permissions id-token: write; GitLab: SIGSTORE_ID_TOKEN) and pin its identity in the trust policy, or release from your laptop.'
    super(
      `A CI release to a connected server is signed only by a keyless CI identity, never the stored test key, and ${why}. ${nextStep}`,
    )
    this.next_step = nextStep
  }
}
