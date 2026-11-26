/**
 * The signer seam of the laptop: release code asks a SignerChoice for a Signer of a scope and signs through it, and
 * never sees a key file path or key bytes. The types live in @baori/signer (the Egret console shares them); this file
 * re-exports them for the CLI.
 */
export type { Signer, SignerChoice, SignerScope } from '@baori/signer'
