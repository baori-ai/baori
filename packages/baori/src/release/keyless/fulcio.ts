/**
 * The Fulcio v2 call: the CI's OIDC token and the ephemeral public key, with a proof of possession over the token's
 * subject, for a short-lived signing certificate with its SCT embedded. A detached SCT is refused, because the
 * verifiers read the SCT from the certificate. A 4xx is Fulcio's answer and stops the release without a fallback.
 */
import { createPublicKey, sign, type KeyObject } from 'node:crypto'

import { releaseSignFailed } from '../release-errors.js'
import { sigstoreCall, type SigstoreLine } from './net.js'

const parsedPart = (part: string): unknown => {
  try {
    return JSON.parse(Buffer.from(part, 'base64url').toString('utf8'))
  } catch {
    return undefined
  }
}

/** The claims of a JWT payload, read without checking its signature: Fulcio checks it. */
export function tokenClaims(token: string): Record<string, unknown> {
  const claims = parsedPart(token.split('.')[1] ?? '')
  if (typeof claims === 'object' && claims !== null) return claims as Record<string, unknown>
  throw releaseSignFailed('the CI identity token is not a JWT')
}

const answerOf = async (response: Response): Promise<string> => {
  const text = await response.text().catch(() => '')
  const message = /"message"\s*:\s*"([^"]{1,200})"/u.exec(text)?.[1]
  return message === undefined ? '' : `: ${message}`
}

const requestOf = (token: string, key: KeyObject): string => {
  const subject = tokenClaims(token).sub
  if (typeof subject !== 'string' || subject === '')
    throw releaseSignFailed('the CI identity token names no subject')
  const publicPem = createPublicKey(key).export({ type: 'spki', format: 'pem' })
  const proof = sign('sha256', Buffer.from(subject), { key, dsaEncoding: 'der' }).toString('base64')
  return JSON.stringify({
    credentials: { oidcIdentityToken: token },
    publicKeyRequest: {
      publicKey: { algorithm: 'ECDSA', content: publicPem },
      proofOfPossession: proof,
    },
  })
}

const chainOf = (answer: unknown): string[] => {
  const embedded = (
    answer as { signedCertificateEmbeddedSct?: { chain?: { certificates?: unknown } } } | undefined
  )?.signedCertificateEmbeddedSct
  const chain = embedded?.chain?.certificates
  if (!Array.isArray(chain) || chain.length === 0 || !chain.every((one) => typeof one === 'string'))
    throw releaseSignFailed('Fulcio gave no certificate with an embedded SCT')
  return chain
}

/** Asks Fulcio for a signing certificate over the key; gives the PEM chain, leaf first. */
export async function fulcioChain(
  line: SigstoreLine,
  token: string,
  key: KeyObject,
): Promise<string[]> {
  const response = await sigstoreCall(line, 'Fulcio', {
    url: `${line.base}/api/v2/signingCert`,
    init: {
      method: 'POST',
      headers: { 'content-type': 'application/json', accept: 'application/json' },
      body: requestOf(token, key),
    },
  })
  if (response.status !== 200 && response.status !== 201)
    throw releaseSignFailed(
      `Fulcio refused the certificate with ${String(response.status)}${await answerOf(response)}`,
    )
  return chainOf(await response.json().catch(() => undefined))
}
