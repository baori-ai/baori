/**
 * DSSE envelopes on node:crypto: the pre-authentication encoding, signing, and verification that checks the shape,
 * the payload type and the signature over the exact PAE bytes before the payload is parsed. A refusal is returned,
 * never thrown, and a refused envelope never yields its payload bytes.
 */
import { createHash } from 'node:crypto'

import { keySet, signUnder, verifyUnder, type TrustedKey } from './keys.js'
import { refuse } from './refusal.js'
import type {
  Envelope,
  PayloadType,
  Refusal,
  Signature,
  SigningKey,
  Verified,
  VerifyOptions,
} from './types.js'

const encoder = new TextEncoder()
const decoder = new TextDecoder('utf-8', { fatal: true })
const BASE64 = /^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/u
const COMPACT_JWS = /^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*\.[A-Za-z0-9_-]*$/u
const MAX_SIGNATURES = 8

/** The DSSE v1 pre-authentication encoding: "DSSEv1 <len type> <type> <len body> <body>", lengths in ASCII decimal. */
export const pae = (payloadType: string, payload: Uint8Array): Uint8Array => {
  const type = encoder.encode(payloadType)
  const head = encoder.encode(
    `DSSEv1 ${String(type.length)} ${payloadType} ${String(payload.length)} `,
  )
  return Buffer.concat([head, payload])
}

/** Signs the exact payload bytes into an envelope under the key's declared scheme. */
export const signEnvelope = (
  payloadType: PayloadType,
  payload: Uint8Array,
  key: SigningKey,
): Envelope => {
  const sig = signUnder(key, Buffer.from(pae(payloadType, payload)))
  return {
    payloadType,
    payload: Buffer.from(payload).toString('base64'),
    signatures: [{ keyid: key.keyid, sig: sig.toString('base64') }],
  }
}

/** The sha256 digest of exact bytes, written sha256:<64 lowercase hex>; bytes are never re-serialised first. */
export const digestOf = (bytes: Uint8Array): string =>
  `sha256:${createHash('sha256').update(bytes).digest('hex')}`

/** Whether exact bytes match a written digest. */
export const matchesDigest = (bytes: Uint8Array, digest: string): boolean =>
  digestOf(bytes) === digest

/**
 * Standard base64 with padding, or undefined. The decoded bytes must encode back to the exact text, so non-zero
 * padding bits are refused as Go's StdEncoding.Strict refuses them and one payload has one envelope text.
 */
export const strictBase64 = (value: unknown): Buffer | undefined => {
  if (typeof value !== 'string' || !BASE64.test(value)) return undefined
  const bytes = Buffer.from(value, 'base64')
  return bytes.toString('base64') === value ? bytes : undefined
}

/** A DSSE envelope after its shape checks, with the decoded payload and signatures. */
interface ParsedEnvelope {
  payloadType: string
  payload: Buffer
  signatures: { keyid: string; sig: Buffer }[]
}

const parseSignature = (one: unknown): { keyid: string; sig: Buffer } | undefined => {
  if (typeof one !== 'object' || one === null) return undefined
  const { keyid = '', sig } = one as Partial<Signature>
  const bytes = strictBase64(sig)
  if (typeof keyid !== 'string' || bytes === undefined || bytes.length === 0) return undefined
  return { keyid, sig: bytes }
}

const parseJson = (text: string): unknown => {
  try {
    return JSON.parse(text)
  } catch {
    return undefined
  }
}

const shapeOf = (value: unknown): ParsedEnvelope | undefined => {
  if (typeof value !== 'object' || value === null) return undefined
  const { payloadType, payload, signatures } = value as Record<string, unknown>
  const body = strictBase64(payload)
  if (typeof payloadType !== 'string' || body === undefined || !Array.isArray(signatures))
    return undefined
  if (signatures.length === 0 || signatures.length > MAX_SIGNATURES) return undefined
  const parsed = signatures.map(parseSignature)
  if (parsed.some((one) => one === undefined)) return undefined
  return { payloadType, payload: body, signatures: parsed as ParsedEnvelope['signatures'] }
}

const textOf = (raw: Uint8Array | string): string | undefined => {
  if (typeof raw === 'string') return raw
  try {
    return decoder.decode(raw)
  } catch {
    return undefined
  }
}

/** Reads an envelope: a compact JWS is jws-refused, anything else that is not a DSSE envelope is malformed-envelope. */
const parseEnvelope = (raw: Uint8Array | string): ParsedEnvelope | Refusal => {
  const text = textOf(raw)?.trim()
  if (text !== undefined && COMPACT_JWS.test(text)) return refuse('jws-refused').refusal
  const parsed = text === undefined ? undefined : shapeOf(parseJson(text))
  return parsed ?? refuse('malformed-envelope').refusal
}

/** Checks the signatures over the PAE bytes: wrong-key when no keyid names a trusted key, else changed-bytes. */
const checkSignatures = (
  envelope: ParsedEnvelope,
  keys: ReadonlyMap<string, TrustedKey>,
): { keyid: string } | Refusal => {
  const signed = Buffer.from(pae(envelope.payloadType, envelope.payload))
  let named = false
  for (const one of envelope.signatures) {
    const trusted = keys.get(one.keyid)
    if (trusted === undefined) continue
    named = true
    if (verifyUnder(trusted, signed, one.sig)) return { keyid: one.keyid }
  }
  return refuse(named ? 'changed-bytes' : 'wrong-key').refusal
}

/** Parses verified payload bytes as JSON; only ever called after every check passed. */
export const verifiedResult = <T>(payload: Buffer, keyid: string): Verified<T> => {
  const text = textOf(payload)
  const value = text === undefined ? undefined : parseJson(text)
  if (value === undefined) return refuse('malformed-envelope')
  return { ok: true, payload: value as T, bytes: new Uint8Array(payload), keyid }
}

const isRefusal = (value: object): value is Refusal => 'code' in value

/**
 * Verifies an envelope against trusted keys in this order: shape (malformed-envelope, jws-refused), payload type
 * (wrong-payload-type), the key set (unsupported-key), the signature (wrong-key, changed-bytes), then parses.
 */
export const verifyEnvelope = <T>(
  raw: Uint8Array | string,
  options: VerifyOptions,
): Promise<Verified<T>> => {
  const envelope = parseEnvelope(raw)
  if (isRefusal(envelope)) return Promise.resolve({ ok: false, refusal: envelope })
  if (envelope.payloadType !== options.payloadType)
    return Promise.resolve(refuse('wrong-payload-type'))
  const keys = keySet(options.keys ?? [])
  if (!keys.ok) return Promise.resolve(keys)
  const signed = checkSignatures(envelope, keys.keys)
  if (isRefusal(signed)) return Promise.resolve({ ok: false, refusal: signed })
  return Promise.resolve(verifiedResult<T>(envelope.payload, signed.keyid))
}
