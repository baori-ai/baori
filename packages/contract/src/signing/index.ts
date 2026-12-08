/**
 * @baori/contract/signing: DSSE envelopes signed and verified with P-256 and RSA-2048 keys under their declared
 * scheme, signed through the Signer contract and carried in Sigstore bundles with a public-key hint, and keyless
 * Sigstore bundles verified offline against the shipped trusted root and an exact identity. The package root never
 * imports this subpath, so only a consumer that verifies loads @sigstore/verify.
 */
export type * from './types.js'
export * from './names.js'
export { auditLine, refusalOf, type RefusalAudit } from './refusal.js'
export {
  keySet,
  keyFits,
  schemeOfAlgorithm,
  loadTrustedRoot,
  rootDueForRenewal,
  rootExpired,
  rootInForce,
  trustKey,
  trustedRootRef,
  type KeySetResult,
  type LoadedRoot,
  type RootResult,
  type TrustedKey,
} from './keys.js'
export { digestOf, matchesDigest, pae, signEnvelope, verifyEnvelope } from './dsse.js'
export { matchIdentity, refreshTrustedRoot, verifyKeyless } from './keyless.js'
export {
  keyRecordOf,
  keySigner,
  lockSigner,
  lockSigningKey,
  newLockKey,
  signEnvelopeWith,
  signLongLivedEnvelope,
  verifyLongLivedEnvelope,
  type Signer,
  type SignerScheme,
} from './signer.js'
export { dsseBundleOf, envelopeOfBundle } from './bundle.js'
