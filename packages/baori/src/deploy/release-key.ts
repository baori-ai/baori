/**
 * Baori's release key generation as release-key.pub carries it, and the two release locks of a pinned image, the
 * TypeScript twin of releaseKey, wholeGeneration and the lock check of runtime/cmd/deploy/pin.go. release-key.pub is
 * a JSON list of key records (FR-48): exactly one key of each algorithm the suite's signing.longLived names, all of
 * one generation, each key id the one its algorithm and public key give (FR-43). The locks are one DSSE signature
 * {keyid, sig} per lock over the PAE of the release payload type and the image payload (C3, FR-15).
 */
import {
  CryptoRefusal,
  cryptoSuite,
  keyId,
  verifyLongLived,
  type KeyRecord,
  type Signature,
} from '@baori/contract/crypto'
import { pae } from '@baori/contract/signing'

import { deployPinRefused } from '../errors/deploy/deploy-errors.js'

/** The DSSE payload type Baori's two release locks sign under, as runtime/internal/imagesig names it. */
export const releaseLockPayloadType = 'application/vnd.baori.release.v1+json'

/** At most this many locks are read, as the Go check reads at most eight DSSE signatures. */
const MAX_LOCKS = 8

/** The algorithms of one release key generation, as the suite's signing.longLived names them. */
const requiredLocks = (): string[] => cryptoSuite.signing.longLived.split('+')

const notRecords = (): never => {
  throw deployPinRefused('the release key shipped with Baori is not a list of key records')
}

const isRecord = (value: unknown): value is KeyRecord => {
  const record = value as Partial<Record<keyof KeyRecord, unknown>> | null
  return (
    typeof record?.kid === 'string' &&
    typeof record.alg === 'string' &&
    typeof record.pub === 'string' &&
    typeof record.generation === 'string' &&
    typeof record.validFrom === 'string' &&
    (record.validTo === undefined || typeof record.validTo === 'string')
  )
}

/** The key records of release-key.pub; each key id must be the one its algorithm and public key give (FR-43). */
function recordsOf(text: string): KeyRecord[] {
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    return notRecords()
  }
  if (!Array.isArray(parsed) || parsed.length === 0 || !parsed.every(isRecord)) return notRecords()
  const ids = new Set<string>()
  for (const record of parsed) {
    if (
      ids.has(record.kid) ||
      keyId(record.alg, Buffer.from(record.pub, 'base64url')) !== record.kid
    )
      return notRecords()
    ids.add(record.kid)
  }
  return parsed
}

/**
 * The release key generation: exactly one key of each required lock, all of one generation. Gives the records and
 * the ECDSA P-256 record the cosign signature verifies with.
 */
export function releaseKeyOf(text: string): { records: KeyRecord[]; ecdsa: KeyRecord } {
  const records = recordsOf(text)
  const byAlg = new Map<string, KeyRecord>()
  for (const record of records) {
    if (byAlg.has(record.alg) || record.generation !== records[0]?.generation)
      throw deployPinRefused('the release key shipped with Baori holds more than one generation')
    byAlg.set(record.alg, record)
  }
  const required = requiredLocks()
  const missing = required.find((alg) => !byAlg.has(alg))
  if (missing !== undefined)
    throw deployPinRefused(`the release key shipped with Baori has no ${missing} key`)
  if (byAlg.size !== required.length)
    throw deployPinRefused(
      'the release key shipped with Baori holds a key of an algorithm the suite does not sign with',
    )
  const ecdsa = byAlg.get('ecdsa-p256-sha256')
  if (ecdsa === undefined)
    throw deployPinRefused('the release key shipped with Baori has no ecdsa-p256-sha256 key')
  return { records, ecdsa }
}

const isLock = (value: unknown): value is Signature => {
  const lock = value as Partial<Record<keyof Signature, unknown>> | null
  return typeof lock?.keyid === 'string' && typeof lock.sig === 'string'
}

const noLocks = (): never => {
  throw deployPinRefused("the pinned image does not carry both of Baori's release locks")
}

/**
 * Baori's two release locks over the payload: under the two-lock rule, every lock the suite requires, valid, from the
 * release key generation. No locks (a cosign- or Sigstore-only release), one lock, or a lock of another key is refused.
 */
export function lockedBy({
  records,
  payload,
  locks,
  now = new Date(),
}: {
  readonly records: KeyRecord[]
  readonly payload: Uint8Array
  readonly locks: unknown
  readonly now?: Date
}): string {
  if (!Array.isArray(locks) || locks.length === 0 || locks.length > MAX_LOCKS) return noLocks()
  if (!locks.every(isLock)) return noLocks()
  try {
    return verifyLongLived(records, pae(releaseLockPayloadType, payload), locks, now).generation
  } catch (error) {
    if (!(error instanceof CryptoRefusal)) throw error
    return noLocks()
  }
}
