/** The keyless part of a desired state's signer: a --ci release sends the Sigstore bundle beside the envelope. */
import type { KeylessSigning } from '../keyless/signer.js'

/** The keyless signing of a signer that signs keyless, whose bundle carries the certificate and log entry. */
export const keylessOf = (signer: object): KeylessSigning | undefined =>
  'keyless' in signer ? (signer.keyless as KeylessSigning) : undefined
