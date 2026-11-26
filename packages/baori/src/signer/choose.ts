/**
 * The SignerChoice of the laptop: the test key for test scope, the presence helper for strict scope. A strict
 * signature never comes from the test key, whichever way it is asked for.
 */
import { signerStrictTestKey } from '../seams/errors.js'
import type { ProjectRef, Signer, SignerChoice, SignerScope } from '../seams/signer.js'
import { thisLaptop, type Laptop } from './places.js'
import { presenceSigner, type PresenceKey } from './presence.js'
import { testKeyId, testKeySigner } from './local-key.js'

/** What the choice needs: the strict key of a project from its trust policy, and the laptop (tests stand in for it). */
export interface SignerChoiceOptions {
  readonly strictKey: (project: ProjectRef) => Promise<PresenceKey>
  readonly laptop?: Laptop
  readonly installed?: string | undefined
}

/** Refuses a signer without presence for strict scope with signer-strict-test-key; returns the signer otherwise. */
export function signerForScope(scope: SignerScope, signer: Signer): Signer {
  if (scope === 'strict' && !signer.presence) throw signerStrictTestKey()
  return signer
}

async function strictSigner(
  project: ProjectRef,
  options: SignerChoiceOptions,
  laptop: Laptop,
): Promise<Signer> {
  const key = await options.strictKey(project)
  if (key.keyid === (await testKeyId(project, laptop))) throw signerStrictTestKey()
  return presenceSigner(key, { project, laptop, installed: options.installed })
}

/** The laptop's SignerChoice: test scope signs with the project's test key, strict scope through the presence helper. */
export function signerChoice(options: SignerChoiceOptions): SignerChoice {
  return async (scope, project) => {
    const laptop = options.laptop ?? thisLaptop()
    if (scope === 'test') return testKeySigner(project, laptop)
    return signerForScope(scope, await strictSigner(project, options, laptop))
  }
}
