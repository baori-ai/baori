/**
 * Named refusals. Each sentence is fixed text that says the fix: it never holds a key, payload bytes, a path or any
 * other value read from the input, so a refusal can be shown and logged as it is.
 */
import type { Refusal, RefusalCode } from './types.js'

const sentences: Readonly<Record<RefusalCode, string>> = {
  'wrong-key':
    'The signature names no trusted key; sign with a key in the trusted key set or add its key entry first.',
  'changed-bytes':
    'The signature does not match the signed bytes under the key declared scheme; sign the exact bytes again with that key.',
  'wrong-payload-type':
    'The envelope carries another payload type than this document expects; sign it with the payload type of this document.',
  'trusted-root-expired':
    'The trusted root in force has expired or cannot be read; install a newer trusted root through a release or a trusted-root document.',
  'trusted-root-older':
    'The offered trusted root is not newer than the one in force or is not signed under it; offer a root with a higher serial signed by a key the root in force names.',
  'identity-name-only':
    'The keyless signer matches only by name; pin and match the source repository and owner identifiers (Fulcio 1.15 and 1.17).',
  'identity-mismatch':
    'The keyless signer is not the pinned identity; sign from the pinned issuer and workflow or update the pin.',
  'unsupported-key':
    'The key is not supported; use a P-256 key or an RSA key of at least 2048 bits whose declared scheme fits it.',
  'malformed-envelope':
    'The input is not a DSSE envelope; send JSON with payloadType, base64 payload and at least one signature.',
  'jws-refused': 'A compact JWS is no longer accepted; update the sender to sign a DSSE envelope.',
}

/** A refusal with its code and fixed sentence. */
export const refusalOf = (code: RefusalCode): Refusal => ({ code, sentence: sentences[code] })

/** A failed verify result for the code. */
export const refuse = (code: RefusalCode): { ok: false; refusal: Refusal } => ({
  ok: false,
  refusal: refusalOf(code),
})

/** What one audit line records of a refusal: no payload, no key material, no path. */
export interface RefusalAudit {
  code: RefusalCode
  document_type: string
  keyid: string
  at: string
}

const printable = (value: string): string => value.replace(/[^A-Za-z0-9._:+/-]/gu, '').slice(0, 128)

/**
 * The audit line of one refusal, so refusals can be counted by reason: the code, the document type, the keyid the
 * envelope named and the time, each reduced to printable id characters.
 */
export const auditLine = (
  refusal: Refusal,
  context: { documentType: string; keyid: string },
  at: Date,
): string => {
  const line: RefusalAudit = {
    code: refusal.code,
    document_type: printable(context.documentType),
    keyid: printable(context.keyid),
    at: at.toISOString(),
  }
  return JSON.stringify(line)
}
