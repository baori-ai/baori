/**
 * The signed offline docs bundle (I10, AF-D101 item 7, AF-D43). The bundle is a signed envelope over a JSON body with a
 * rising serial and an expiry. It is verified with the docs public key in docs-key.pub, which ships empty: until the
 * owner fills it, every load fails closed with docs_key_unset. The private key never enters the repository; the build
 * script reads it from outside.
 */
import { Buffer } from 'node:buffer'
import { createPublicKey, verify, type KeyObject } from 'node:crypto'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

/** The payload type the bundle's signature binds. */
export const DOCS_PAYLOAD_TYPE = 'application/vnd.baori.docs-bundle.v1+json'

/** The committed public key file. From src/docs and dist/docs alike it resolves to src/docs/docs-key.pub. */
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

/** The docs public key, or docs_key_unset when the file is empty, missing or not an Ed25519 public key. */
export function docsKey(pem: string): KeyObject {
  if (pem.trim() === '')
    throw new DocsRefusal('docs_key_unset', 'The docs public key is empty in this build.')
  const key = publicKeyOrNone(pem)
  if (key?.asymmetricKeyType === 'ed25519') return key
  throw new DocsRefusal('docs_key_unset', 'The docs public key is not an Ed25519 public key.')
}

/** The public key in a PEM text, or undefined when it does not read, so an unreadable key fails closed. */
function publicKeyOrNone(pem: string): KeyObject | undefined {
  try {
    return createPublicKey(pem)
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

/** The signed envelope checked against the key: its body, or docs_bundle_refused. */
function verifiedBody(envelopeText: string, key: KeyObject): DocsBundle {
  const envelope = parsed(envelopeText)
  if (
    !isRecord(envelope) ||
    envelope.payloadType !== DOCS_PAYLOAD_TYPE ||
    typeof envelope.payload !== 'string' ||
    typeof envelope.signature !== 'string'
  )
    throw refused('The docs bundle is not a signed docs envelope.')
  const body = Buffer.from(envelope.payload, 'base64')
  const signature = Buffer.from(envelope.signature, 'base64')
  if (!verify(null, pae(DOCS_PAYLOAD_TYPE, body), key, signature))
    throw refused('The docs bundle signature does not verify against the docs key.')
  return bodyOf(parsed(body.toString('utf8')))
}

/** Where the highest serial seen so far is kept, so an older bundle cannot come back (AF-D43). */
export interface SerialStore {
  readonly read: () => number
  readonly write: (serial: number) => void
}

/** Verifies a bundle and records its serial. A serial lower than the installed one is refused. */
export function loadBundle(envelopeText: string, pem: string, serials: SerialStore): DocsBundle {
  const key = docsKey(pem)
  const body = verifiedBody(envelopeText, key)
  const installed = serials.read()
  if (body.serial < installed)
    throw refused(
      `The docs bundle has serial ${String(body.serial)}, lower than the installed ${String(installed)}.`,
    )
  if (body.serial > installed) serials.write(body.serial)
  return body
}
