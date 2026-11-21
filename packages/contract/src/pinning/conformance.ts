import { createPublicKey, verify } from 'node:crypto'

import { loadSchema, newAjv } from '../validate.js'

/** Why a document is refused, in the classes the observed state counts: document, signature, action and replay. */
export type RefusalCode = 'document' | 'signature' | 'action' | 'replay'

export type Verdict = { verdict: 'accept' } | { verdict: 'refuse'; code: RefusalCode }

/**
 * One fixture of the conformance kit: a signed document, held as its three dot-separated parts so no line of the kit
 * reads as a token, and the verdict every runner must give.
 */
export interface KitCase {
  name: string
  token_parts: [string, string, string]
  verdict: 'accept' | 'refuse'
  code?: RefusalCode
}

/** One pinned P-256 document key of the kit, as a public JWK with its key id. */
export interface KitKey {
  kid: string
  kty: string
  crv: string
  x: string
  y: string
}

/** The conformance kit: the pinned document keys, the clock, the last applied issue time and the cases. */
export interface Kit {
  contract_version: string
  schema: string
  keys: { keys: KitKey[] }
  now: number
  last_iat: number
  cases: KitCase[]
}

const FORBIDDEN_HEADERS = ['jku', 'x5u', 'jwk', 'x5c', 'crit']

const desiredState = newAjv().compile(loadSchema('protocol/desired-state.json'))

const decode = (part: string): unknown =>
  JSON.parse(Buffer.from(part, 'base64url').toString('utf8'))

const signedBy = (kit: Kit, parts: string[]): boolean => {
  const [head = '', body = '', signature = ''] = parts
  const header = decode(head) as Record<string, unknown>
  const jwk = kit.keys.keys.find((key) => key.kid === header.kid)
  if (header.alg !== 'ES256' || jwk === undefined) return false
  if (FORBIDDEN_HEADERS.some((name) => name in header)) return false
  const key = createPublicKey({
    key: { kty: jwk.kty, crv: jwk.crv, x: jwk.x, y: jwk.y },
    format: 'jwk',
  })
  const bytes = Buffer.from(signature, 'base64url')
  return (
    bytes.length === 64 &&
    verify('sha256', Buffer.from(`${head}.${body}`), { key, dsaEncoding: 'ieee-p1363' }, bytes)
  )
}

const signatureHolds = (kit: Kit, parts: string[]): boolean => {
  try {
    return parts.length === 3 && signedBy(kit, parts)
  } catch {
    return false
  }
}

const refuse = (code: RefusalCode): Verdict => ({ verdict: 'refuse', code })

const shapeVerdict = (payload: Record<string, unknown>): Verdict | undefined => {
  if (desiredState(payload)) return undefined
  const offList = (desiredState.errors ?? []).some((error) =>
    error.instancePath.startsWith('/actions'),
  )
  return refuse(offList ? 'action' : 'document')
}

const timeVerdict = (kit: Kit, payload: Record<string, unknown>): Verdict => {
  const { exp, nbf, iat } = payload as { exp?: number; nbf?: number; iat: number }
  if ((exp !== undefined && kit.now > exp) || (nbf !== undefined && kit.now < nbf))
    return refuse('document')
  if (iat === kit.last_iat) return refuse('replay')
  if (iat < kit.last_iat) return refuse('document')
  return { verdict: 'accept' }
}

/**
 * The TS runner of the conformance kit, for Egret's simulator: checks the signature under the pinned keys alone, the
 * closed desired-state schema with its closed list of actions, the time window, and that the document is newer than
 * the last applied. The Go runner in runtime/internal/egret/conformance gives the same verdict for every case.
 */
/** The compact JWS a kit case holds, its three parts joined by dots. */
export const tokenOf = (one: KitCase): string => one.token_parts.join('.')

export const verdictOf = (kit: Kit, token: string): Verdict => {
  const parts = token.split('.')
  if (!signatureHolds(kit, parts)) return refuse('signature')
  let payload: Record<string, unknown>
  try {
    payload = decode(parts[1] ?? '') as Record<string, unknown>
  } catch {
    return refuse('document')
  }
  return shapeVerdict(payload) ?? timeVerdict(kit, payload)
}
