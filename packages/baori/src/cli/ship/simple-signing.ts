import type { SignImage } from '../build/image/cosign.js'

/** The critical.type of every cosign simple-signing payload, as the Go verifier (imagesig) checks it. */
const simpleSigningType = 'cosign container image signature'

/** The cosign simple-signing payload naming the image's repository and digest. */
export function payloadOf(repository: string, digest: string): string {
  return JSON.stringify({
    critical: {
      identity: { 'docker-reference': repository },
      image: { 'docker-manifest-digest': digest },
      type: simpleSigningType,
    },
    optional: null,
  })
}

interface Bundle {
  readonly base64Signature?: unknown
  readonly messageSignature?: { readonly signature?: unknown }
}

/** The base64 signature inside a cosign sign-blob bundle, in the older or the newer bundle form. */
export function signatureOf(bundle: string): string {
  let parsed: Bundle
  try {
    parsed = JSON.parse(bundle) as Bundle
  } catch {
    throw new Error('the signature bundle is not JSON')
  }
  const signature = parsed.base64Signature ?? parsed.messageSignature?.signature
  if (typeof signature !== 'string' || signature === '') {
    throw new Error('the signature bundle holds no signature')
  }
  return signature
}

/** A signed payload: the payload, the cosign bundle and the base64 signature the Go verifier reads. */
export interface SignedPayload {
  readonly payload: string
  readonly bundle: string
  readonly signature: string
}

/**
 * Signs the simple-signing payload with the customer's key through the build's signing seam: the
 * payload is the blob cosign signs, so the signature travels with the image and no registry is read.
 */
export async function signPayload(
  payload: string,
  keyPath: string,
  sign: SignImage,
): Promise<SignedPayload> {
  const bundle = await sign({ digest: payload, keyPath })
  return { payload, bundle, signature: signatureOf(bundle) }
}

/** Whether an image is named by digest: repository@sha256:<64 lowercase hex>. */
export function isPinned(image: string): boolean {
  return /^[^@\s]+@sha256:[0-9a-f]{64}$/u.test(image)
}
