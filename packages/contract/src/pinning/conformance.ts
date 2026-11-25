import { verifyEnvelope } from '../signing/dsse.js'
import type { PayloadType, PublicKeyRef, RefusalCode, SignatureScheme } from '../signing/types.js'
import { loadSchema, newAjv } from '../validate.js'

/** A C9 refusal code: the connector's document codes, or the signing code itself for a signature failure. */
export type C9Code =
  | 'document-window'
  | 'document-replay'
  | 'document-older'
  | 'document-shape'
  | 'action-off-list'
  | RefusalCode

/** The class the observed state counts a refusal under: document, signature, action or replay. */
export type RefusalClass = 'document' | 'signature' | 'action' | 'replay'

export type Verdict =
  { verdict: 'accept' } | { verdict: 'refuse'; code: C9Code; class: RefusalClass }

/**
 * One case of the C9 conformance kit: the exact input (a DSSE envelope as text, or a compact JWS held as its parts so
 * no line of the kit reads as a token) and the verdict every runner must give.
 */
export interface KitCase {
  name: string
  input?: string
  input_parts?: string[]
  verdict: 'accept' | 'refuse'
  code?: C9Code
  class?: RefusalClass
}

/** One pinned document key of the kit, a keyEntry of common.json with its declared scheme. */
export interface KitKey {
  keyid: string
  scheme: SignatureScheme
  public_key: string
}

/** The C9 kit: the pinned keys, the clock, the last applied sequence, the nonces seen and the cases. */
export interface Kit {
  contract_version: string
  schema: string
  payload_type: PayloadType
  keys: KitKey[]
  now: string
  last_sequence: number
  seen_nonces: string[]
  cases: KitCase[]
}

/** How far a clock may be off, and how long a desired state may live, in milliseconds. */
const SKEW_MS = 60_000
const LIFETIME_MS = 3_600_000

const ajv = newAjv()
ajv.addSchema(loadSchema('common.json'))
const desiredState = ajv.compile(loadSchema('protocol/desired-state.json'))

const refuse = (code: C9Code, kind: RefusalClass): Verdict => ({
  verdict: 'refuse',
  code,
  class: kind,
})

/** The exact input of a kit case: its envelope text, or its parts joined by dots. */
export const inputOf = (one: KitCase): string => one.input ?? (one.input_parts ?? []).join('.')

const shapeVerdict = (payload: unknown): Verdict | undefined => {
  if (desiredState(payload)) return undefined
  const offList = (desiredState.errors ?? []).some((error) =>
    error.instancePath.startsWith('/actions'),
  )
  return offList ? refuse('action-off-list', 'action') : refuse('document-shape', 'document')
}

interface Freshness {
  issued_at: string
  expires_at: string
  nonce: string
  sequence: number
}

const freshVerdict = (kit: Kit, fresh: Freshness): Verdict => {
  const now = Date.parse(kit.now)
  const issued = Date.parse(fresh.issued_at)
  const expires = Date.parse(fresh.expires_at)
  const outside =
    issued > now + SKEW_MS || now > expires + SKEW_MS || expires - issued > LIFETIME_MS
  if (outside) return refuse('document-window', 'document')
  if (kit.seen_nonces.includes(fresh.nonce)) return refuse('document-replay', 'replay')
  if (fresh.sequence <= kit.last_sequence) return refuse('document-older', 'document')
  return { verdict: 'accept' }
}

const keysOf = (kit: Kit): PublicKeyRef[] =>
  kit.keys.map((key) => ({ keyid: key.keyid, scheme: key.scheme, publicKeyPem: key.public_key }))

/**
 * The TS runner of the C9 conformance kit, for Egret's simulator: verifies the DSSE envelope under the pinned keys and
 * the desired-state payload type before reading it (a signature failure gives the signing code itself), then the
 * closed desired-state schema with its closed list of actions, the freshness window with 60 seconds of skew and a one
 * hour lifetime, a nonce already seen, and a sequence not above the last applied. The Go runner in
 * runtime/internal/egret/conformance gives the same verdict for every case.
 */
export const verdictOf = async (kit: Kit, raw: string): Promise<Verdict> => {
  const signed = await verifyEnvelope<unknown>(raw, {
    payloadType: kit.payload_type,
    keys: keysOf(kit),
  })
  if (!signed.ok) return refuse(signed.refusal.code, 'signature')
  return shapeVerdict(signed.payload) ?? freshVerdict(kit, signed.payload as Freshness)
}
