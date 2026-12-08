/**
 * Baori's two release locks (C3, FR-15): beside a release's own signature (Sigstore keyless, or the CI's stored key),
 * one ECDSA P-256 and one ML-DSA-65 signature from the stored CI release lock generation. The generation lives in a
 * protected environment secret and is changed every 90 days under the D173 rules: a key signs only from its announce
 * date on, and a generation past its change period is refused. The locks are a separate DSSE envelope over the same
 * release.json bytes, written as release.locks.json, so the Sigstore bundle stays exactly as the protocol needs. A
 * release checked without both locks of one generation is refused. Nothing here names key bytes.
 */
import { createPrivateKey, type KeyObject } from 'node:crypto'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { CryptoRefusal, cryptoSuite, type KeyRecord } from '@baori/contract/crypto'
import {
  keyRecordOf,
  lockSigningKey,
  signLongLivedEnvelope,
  verifyLongLivedEnvelope,
  type Envelope,
} from '@baori/contract/signing'

import { releaseSignFailed } from '../release-errors.js'

type Env = (name: string) => string | undefined

/** One private key of the secret: a PKCS#8 PEM, or the base64 of its DER. */
const privateKeyOf = (text: string): KeyObject =>
  text.includes('-----BEGIN')
    ? createPrivateKey({ key: text.replace(/\\n/gu, '\n'), format: 'pem' })
    : createPrivateKey({ key: Buffer.from(text, 'base64'), format: 'der', type: 'pkcs8' })

/** The protected environment secret that holds the stored CI release lock generation. */
const releaseLockVariable = 'BAORI_RELEASE_LOCK_KEYS'

/** The DSSE payload type of a release, which Baori's two release locks sign under. */
const releasePayloadType = 'application/vnd.baori.release.v1+json'

/** The file Baori's two release locks are written to, beside release.json and release.sigstore.json. */
export const releaseLocksFile = 'release.locks.json'

/** How many days one release lock generation signs: the suite's server key change period (90 days, D183). */
const lockDays = (): number => Number(/^(\d+)d$/u.exec(cryptoSuite.rotation.serverKey)?.[1] ?? 90)

/** Baori's two release locks of one stored CI generation: its key records and the signing of a release. */
export interface ReleaseLocks {
  readonly generation: string
  /** The generation's public key records (FR-48), for the trust policy and release-key.pub. */
  readonly records: readonly KeyRecord[]
  /** Both locks over the release bytes: one DSSE envelope, one signature per lock, over the release PAE. */
  lock(payload: Uint8Array): Promise<Envelope>
}

const locksUnreadable = (): Error =>
  releaseSignFailed(
    `the stored CI release lock generation in ${releaseLockVariable} is not a JSON object with a generation, a validFrom date and one PKCS#8 key per release lock`,
  )

/** The lock algorithm a private key signs with, read from the key itself. */
const lockAlgOf = (key: KeyObject): string | undefined => {
  if (key.asymmetricKeyType === 'ml-dsa-65') return 'ml-dsa-65'
  if (key.asymmetricKeyType === 'ec' && key.asymmetricKeyDetails?.namedCurve === 'prime256v1')
    return 'ecdsa-p256-sha256'
  return undefined
}

const generationOf = (value: string) => {
  let document: { generation?: unknown; validFrom?: unknown; keys?: unknown }
  try {
    const text = value.trim().startsWith('{')
      ? value
      : Buffer.from(value.trim(), 'base64').toString('utf8')
    document = JSON.parse(text) as typeof document
  } catch {
    throw locksUnreadable()
  }
  const { generation, validFrom, keys } = document
  if (
    typeof generation !== 'string' ||
    generation === '' ||
    typeof validFrom !== 'string' ||
    Number.isNaN(Date.parse(validFrom)) ||
    !Array.isArray(keys) ||
    !keys.every((one) => typeof one === 'string')
  )
    throw locksUnreadable()
  try {
    return { generation, validFrom, keys: keys.map((one: string) => privateKeyOf(one)) }
  } catch {
    throw locksUnreadable()
  }
}

/** Refuses a generation not yet announced, or older than the change period: it must be changed (D173, D183). */
const inDate = (validFrom: string, now: Date): void => {
  const from = Date.parse(validFrom)
  if (from > now.getTime())
    throw releaseSignFailed(
      `the stored CI release lock generation in ${releaseLockVariable} is valid only from ${validFrom}; a key signs only after it is announced`,
    )
  const days = lockDays()
  if (now.getTime() - from > days * 86_400_000)
    throw releaseSignFailed(
      `the stored CI release lock generation in ${releaseLockVariable} is older than ${String(days)} days; add a new generation, announce it in the trust policy and store it in the secret`,
    )
}

/** The page that says what the release lock secret holds, named in the refusal. */
const releaseLocksDoc = 'docs/modules/guard/features/cryptojob/api.md'

const notSet = `${releaseLockVariable} is not set, so add it to this job as a protected secret holding the release lock keys, as ${releaseLocksDoc} describes`

/** Refuses, before anything is signed, a CI release whose job holds no release lock secret: one sentence naming it. */
export const requireReleaseLocks = (env: Env): void => {
  if ((env(releaseLockVariable) ?? '').trim() === '') throw releaseSignFailed(notSet)
}

/**
 * The stored CI release lock generation of the CI environment, or undefined when the secret is not set: exactly one
 * key per lock the suite's signing.longLived names, in date. Nothing it says names key bytes.
 */
export function releaseLocksOf(env: Env, now: Date = new Date()): ReleaseLocks | undefined {
  const value = env(releaseLockVariable)
  if (value === undefined || value.trim() === '') return undefined
  const stored = generationOf(value)
  inDate(stored.validFrom, now)
  const required = cryptoSuite.signing.longLived.split('+')
  const algs = stored.keys.map(lockAlgOf)
  const whole =
    algs.length === required.length &&
    required.every((alg) => algs.filter((one) => one === alg).length === 1)
  if (!whole)
    throw releaseSignFailed(
      `the stored CI release lock generation in ${releaseLockVariable} needs exactly one key of each release lock (${required.join(', ')})`,
    )
  const dates = { generation: stored.generation, validFrom: stored.validFrom }
  const signing = stored.keys.map((key, at) =>
    lockSigningKey(algs[at] ?? '', key, dates.generation),
  )
  return {
    generation: stored.generation,
    records: stored.keys.map((key, at) => keyRecordOf(algs[at] ?? '', key, dates)),
    lock: async (payload) => {
      try {
        return await signLongLivedEnvelope(releasePayloadType, payload, signing)
      } catch {
        throw releaseSignFailed(
          `the stored CI release lock generation in ${releaseLockVariable} could not sign`,
        )
      }
    },
  }
}

/**
 * Adds Baori's two release locks beside a written release: release.locks.json, over the exact release.json bytes.
 * The Sigstore bundle is not touched. Gives the path written.
 */
export async function lockRelease(folder: string, locks: ReleaseLocks): Promise<string> {
  const payload = readFileSync(join(folder, 'release.json'))
  const envelope = await locks.lock(new Uint8Array(payload))
  const path = join(folder, releaseLocksFile)
  writeFileSync(path, `${JSON.stringify(envelope)}\n`)
  return path
}

/**
 * Checks Baori's two release locks of a written release against the trusted key records: release.locks.json must be
 * a release envelope over the exact release.json bytes, passing the two-lock rule. A release signed by Sigstore or a
 * stored key alone (no locks file) or with one lock is refused. Gives the generation that passed.
 */
export function checkReleaseLocks(
  folder: string,
  records: KeyRecord[],
  now: Date = new Date(),
): string {
  const path = join(folder, releaseLocksFile)
  if (!existsSync(path))
    throw releaseSignFailed(
      "the release carries no Baori release locks: a release signed by Sigstore alone is refused; sign it with both of Baori's release locks",
    )
  let envelope: Envelope
  try {
    envelope = JSON.parse(readFileSync(path, 'utf8')) as Envelope
  } catch {
    throw releaseSignFailed(`${releaseLocksFile} is not a DSSE envelope`)
  }
  if (envelope.payloadType !== releasePayloadType || !Array.isArray(envelope.signatures))
    throw releaseSignFailed(`${releaseLocksFile} is not a release envelope`)
  try {
    const checked = verifyLongLivedEnvelope(envelope, records, now)
    if (!Buffer.from(checked.payload).equals(readFileSync(join(folder, 'release.json'))))
      throw releaseSignFailed(
        'the release locks are over other bytes than the written release.json',
      )
    return checked.generation
  } catch (error) {
    if (!(error instanceof CryptoRefusal)) throw error
    throw releaseSignFailed(
      "the release does not carry both of Baori's release locks from one generation of its keys",
    )
  }
}
