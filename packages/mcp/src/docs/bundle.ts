/**
 * The signed offline docs bundle (I10, AF-D101 item 7, AF-D43). The bundle is a DSSE envelope over a JSON body with a
 * rising serial and an expiry, signed with both long-lived locks (ECDSA P-256 and ML-DSA-65) of one docs key
 * generation (FR-48). It is verified under the two-lock rule (FR-49) with the docs key records in docs-key.pub, which
 * ships empty: until the owner fills it, every load fails closed with docs_key_unset. The private keys never enter the
 * repository; the build script reads them from outside.
 */
import { Buffer } from 'node:buffer'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import {
  decodePublicKey,
  verifyLongLived,
  type KeyRecord,
  type Signature,
} from '@baori/contract/crypto'

/** The payload type the bundle's signature binds. */
export const DOCS_PAYLOAD_TYPE = 'application/vnd.baori.docs-bundle.v1+json'

/** The committed key record file (a JSON list of key records). From src/docs and dist/docs it is src/docs/docs-key.pub. */
export const DOCS_KEY_FILE: string = fileURLToPath(
  new URL('../../src/docs/docs-key.pub', import.meta.url),
)

/** The codes a docs load or search may fail with, each from the standard's error table. */
export type DocsCode = 'docs_key_unset' | 'docs_bundle_refused' | 'cursor_invalid'

const nextSteps: Readonly<Record<DocsCode, string>> = {
  docs_key_unset: 'Install a released baori; a development build has no docs key.',
  docs_bundle_refused: 'Reinstall a released baori to get a docs bundle that verifies.',
  cursor_invalid: 'Call docs_search again without a cursor.',
}

/** A docs failure with a stable code and the next step a person or an AI can take. */
export class DocsRefusal extends Error {
  readonly code: DocsCode
  readonly nextStep: string
  constructor(code: DocsCode, message: string) {
    super(message)
    this.name = 'DocsRefusal'
    this.code = code
    this.nextStep = nextSteps[code]
  }
}

/** One page of the docs. */
export interface DocsPage {
  readonly id: string
  readonly title: string
  readonly text: string
}

/** The signed body: the serial only rises; past expires_at the answers are marked old. */
export interface DocsBundle {
  readonly serial: number
  readonly updated_at: string
  readonly expires_at: string
  readonly pages: readonly DocsPage[]
}

/** DSSE pre-authentication encoding: the bytes the signature covers. */
export function pae(payloadType: string, body: Buffer): Buffer {
  const head = `DSSEv1 ${String(Buffer.byteLength(payloadType))} ${payloadType} ${String(body.length)} `
  return Buffer.concat([Buffer.from(head), body])
}

/**
 * The docs key records, or docs_key_unset when the file is empty, missing or not a list of key records whose public
 * keys read as their algorithm.
 */
export function docsKey(text: string): KeyRecord[] {
  if (text.trim() === '')
    throw new DocsRefusal('docs_key_unset', 'The docs public key is empty in this build.')
  const records = recordsOrNone(text)
  if (records !== undefined && records.length > 0) return records
  throw new DocsRefusal('docs_key_unset', 'The docs public keys are not key records.')
}

const isText = (value: unknown): value is string => typeof value === 'string'

const isRecordShape = (value: unknown): value is KeyRecord =>
  isRecord(value) &&
  [value.kid, value.alg, value.pub, value.generation, value.validFrom].every(isText) &&
  (value.validTo === undefined || isText(value.validTo))

/** The key records in a text, or undefined when one does not read, so an unreadable key fails closed. */
function recordsOrNone(text: string): KeyRecord[] | undefined {
  try {
    const value = JSON.parse(text) as unknown
    if (!Array.isArray(value) || !value.every(isRecordShape)) return undefined
    for (const record of value) decodePublicKey(record)
    return value
  } catch {
    return undefined
  }
}

/** The text of a file, or empty when it cannot be read. */
export function readOrEmpty(path: string): string {
  try {
    return readFileSync(path, 'utf8')
  } catch {
    return ''
  }
}

const refused = (message: string): DocsRefusal => new DocsRefusal('docs_bundle_refused', message)

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const isDate = (value: unknown): value is string =>
  typeof value === 'string' && !Number.isNaN(Date.parse(value))

const isPage = (value: unknown): value is DocsPage =>
  isRecord(value) &&
  typeof value.id === 'string' &&
  typeof value.title === 'string' &&
  typeof value.text === 'string'

function bodyOf(value: unknown): DocsBundle {
  if (
    !isRecord(value) ||
    !Number.isSafeInteger(value.serial) ||
    (value.serial as number) < 1 ||
    !isDate(value.updated_at) ||
    !isDate(value.expires_at) ||
    !Array.isArray(value.pages) ||
    !value.pages.every(isPage)
  )
    throw refused('The docs bundle body is not in the right shape.')
  return value as unknown as DocsBundle
}

function parsed(text: string): unknown {
  try {
    return JSON.parse(text) as unknown
  } catch {
    throw refused('The docs bundle is not valid JSON.')
  }
}

const isSignature = (value: unknown): value is Signature =>
  isRecord(value) && isText(value.keyid) && isText(value.sig)

/** The signed envelope checked against the key records under the two-lock rule: its body, or docs_bundle_refused. */
function verifiedBody(envelopeText: string, keys: KeyRecord[]): DocsBundle {
  if (envelopeText.trim() === '')
    throw refused('This build of Baori has no docs bundle, so nothing was searched.')
  const envelope = parsed(envelopeText)
  if (
    !isRecord(envelope) ||
    envelope.payloadType !== DOCS_PAYLOAD_TYPE ||
    typeof envelope.payload !== 'string' ||
    !Array.isArray(envelope.signatures) ||
    !envelope.signatures.every(isSignature)
  )
    throw refused('The docs bundle is not a signed docs envelope.')
  const body = Buffer.from(envelope.payload, 'base64')
  try {
    verifyLongLived(keys, pae(DOCS_PAYLOAD_TYPE, body), envelope.signatures)
  } catch {
    throw refused('The docs bundle does not carry both locks of one docs key generation.')
  }
  return bodyOf(parsed(body.toString('utf8')))
}

/** Where the highest serial seen so far is kept, so an older bundle cannot come back (AF-D43). */
export interface SerialStore {
  readonly read: () => number
  readonly write: (serial: number) => void
}

/** Verifies a bundle and records its serial. A serial lower than the installed one is refused. */
export function loadBundle(
  envelopeText: string,
  keyText: string,
  serials: SerialStore,
): DocsBundle {
  const body = verifiedBody(envelopeText, docsKey(keyText))
  const installed = serials.read()
  if (body.serial < installed)
    throw refused(
      `The docs bundle has serial ${String(body.serial)}, lower than the installed ${String(installed)}.`,
    )
  if (body.serial > installed) serials.write(body.serial)
  return body
}
