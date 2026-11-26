/**
 * The signer seam of the laptop: release code asks a SignerChoice for a Signer of a scope and signs through it, and
 * never sees a key file path or key bytes. The Signer itself is the contract's (ruling Q1).
 */
import type { PinnedProject } from '@baori/contract'
import type { Signer } from '@baori/contract/signing'

export type { Signer, SignerScheme } from '@baori/contract/signing'

/** The scope of a signature: test for test environments, strict for production. */
export type SignerScope = 'test' | 'strict'

/** The project a signature is for: its folder and its pinned id from .baori/pinned/project.json. */
export interface ProjectRef {
  readonly root: string
  readonly id: PinnedProject['id']
}

/** Picks the Signer for a scope and project: the test key for test, the presence helper for strict. */
export type SignerChoice = (scope: SignerScope, project: ProjectRef) => Promise<Signer>
