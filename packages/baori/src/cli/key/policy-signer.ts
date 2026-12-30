import type { Signer } from '@baori/contract/signing'
import {
  presenceSigner,
  presenceStore,
  thisLaptop,
  type PresenceKey,
  type PresenceStore,
  type ProjectRef,
} from '@baori/signer'

import { asBuildError } from '../signer-refusal.js'

/** The signer of a presence key, with where its helper says the key sits, which the policy records. */
export type PolicySigner = Signer & { readonly store: PresenceStore }

/** The signer of the presence helper on this laptop, its refusals in the CLI's own words. */
export async function helperSigner(key: PresenceKey, project: ProjectRef): Promise<PolicySigner> {
  const place = { project, laptop: thisLaptop() }
  try {
    const signer = await presenceSigner(key, place)
    return { ...signer, store: await presenceStore(key, place) }
  } catch (error) {
    throw asBuildError(error)
  }
}
