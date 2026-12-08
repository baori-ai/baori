/**
 * The two-lock rule for long-lived signatures (FR-12, FR-49, D170), the same rule as Go cryptojob/twolock. The locks
 * required are read from the suite's signing.longLived, never from the message or its label. A key generation passes
 * only when each required algorithm has exactly one valid signature from a key of that generation; a key whose
 * algorithm the suite does not know refuses the whole envelope. Signatures whose key id is not known are not counted.
 * A key is counted from its validFrom on; its validTo only ends its signing, so an old signature still verifies.
 */
import type { KeyObject } from 'node:crypto'

import { jobsFor } from './jobs.js'
import {
  encodePublicKey,
  keyIdOf,
  localSigningKey,
  signDriver,
  type CryptoJobs,
} from './registry.js'
import { CryptoRefusal, algorithmsOf, loadCryptoSuite } from './suite.js'
import type { CryptoSuite, KeyRecord, Signature, SigningKey } from './types.js'

const JOB = 'signing.longLived'

const refuse = (sentence: string, kid?: string): never => {
  throw new CryptoRefusal(JOB, sentence, kid)
}

/** What verifyLongLived checks: the key records, the signed bytes, the signatures and the time. */
export interface LongLivedCheck {
  keys: KeyRecord[]
  payload: Uint8Array
  sigs: Signature[]
  now?: Date
}

/** The two-lock jobs of one suite. */
export interface TwoLock {
  signLongLived: (generation: SigningKey[], payload: Uint8Array) => Promise<Signature[]>
  verify: (check: LongLivedCheck) => { generation: string }
}

/** The one key of each required algorithm in a generation, in suite order; refuses a missing, extra or mixed key. */
function locksOf(required: string[], generation: SigningKey[]): SigningKey[] {
  const ids = new Set(generation.map((key) => key.generation))
  if (ids.size > 1) refuse('A long-lived signature is made by the keys of one generation only.')
  const extra = generation.find((key) => !required.includes(key.alg))
  if (extra !== undefined) refuse(`The ${JOB} job does not sign with ${extra.alg}.`, extra.kid)
  return required.map((alg) => {
    const [only, ...more] = generation.filter((key) => key.alg === alg)
    return only !== undefined && more.length === 0
      ? only
      : refuse(`A long-lived signature needs exactly one ${alg} key in its generation.`)
  })
}

/** The key records by key id; two records with one key id refuse the whole envelope. */
function recordsById(keys: KeyRecord[]): Map<string, KeyRecord> {
  const byId = new Map<string, KeyRecord>()
  for (const record of keys) {
    if (byId.has(record.kid)) refuse(`Two key records name the key ${record.kid}.`, record.kid)
    byId.set(record.kid, record)
  }
  return byId
}

/** Per generation: how many signatures of each algorithm it carries, how many verify, and when it began. */
interface Tally {
  named: Map<string, number>
  valid: Map<string, number>
  from: number
}

const bump = (counts: Map<string, number>, alg: string): void => {
  counts.set(alg, (counts.get(alg) ?? 0) + 1)
}

/** Whether one signature verifies under its record; a refusal of the job counts as not valid. */
function verifies(
  jobs: CryptoJobs,
  record: KeyRecord,
  signed: { payload: Uint8Array; sig: Signature },
) {
  try {
    jobs.verifyWith(JOB, record, signed)
    return true
  } catch (error) {
    if (error instanceof CryptoRefusal) return false
    throw error
  }
}

/** The rule of one suite over one envelope. */
class Rule {
  readonly tallies = new Map<string, Tally>()
  readonly suite: Readonly<CryptoSuite>
  readonly jobs: CryptoJobs
  readonly required: string[]
  constructor(suite: Readonly<CryptoSuite>, jobs: CryptoJobs, required: string[]) {
    this.suite = suite
    this.jobs = jobs
    this.required = required
  }

  /** A required algorithm, an in-date stillAccepted one (not counted), or a refusal of the whole envelope. */
  counts(record: KeyRecord, now: Date): boolean {
    if (this.required.includes(record.alg)) return Date.parse(record.validFrom) <= now.getTime()
    const today = now.toISOString().slice(0, 10)
    const old = this.suite.stillAccepted.some(
      (one) => one.job === JOB && one.algorithm === record.alg && one.endDate >= today,
    )
    return old
      ? false
      : refuse(`The key ${record.kid} is a ${record.alg} key, which the suite does not know.`)
  }

  add(record: KeyRecord, signed: { payload: Uint8Array; sig: Signature }): void {
    const from = Date.parse(record.validFrom)
    const tally: Tally = this.tallies.get(record.generation) ?? {
      named: new Map<string, number>(),
      valid: new Map<string, number>(),
      from,
    }
    this.tallies.set(record.generation, tally)
    bump(tally.named, record.alg)
    if (verifies(this.jobs, record, signed)) bump(tally.valid, record.alg)
  }

  /** The newest generation whose every required lock has exactly one signature, and that one verifies. */
  passed(): string | undefined {
    const whole = ({ named, valid }: Tally): boolean =>
      this.required.every((alg) => named.get(alg) === 1 && valid.get(alg) === 1)
    const passing = [...this.tallies].filter(([, tally]) => whole(tally))
    passing.sort(([, a], [, b]) => b.from - a.from)
    return passing[0]?.[0]
  }
}

/** The two-lock jobs of a suite. index.ts serves the shipped suite's; tests and the swap drill build theirs. */
export function twoLockFor(suite: Readonly<CryptoSuite>): TwoLock {
  const jobs = jobsFor(suite)
  const required = algorithmsOf(suite, JOB)
  return {
    async signLongLived(generation, payload) {
      const locks = locksOf(required, generation)
      return await Promise.all(locks.map((key) => jobs.signWith(JOB, key, payload)))
    },
    verify({ keys, payload, sigs, now = new Date() }) {
      const byId = recordsById(keys)
      const rule = new Rule(suite, jobs, required)
      for (const sig of sigs) {
        const record = byId.get(sig.keyid)
        if (record !== undefined && rule.counts(record, now)) rule.add(record, { payload, sig })
      }
      const generation =
        rule.passed() ??
        refuse(`No key generation carries one valid ${required.join(' and one ')} lock.`)
      return { generation }
    },
  }
}

let shipped: TwoLock | undefined

/** The two-lock jobs of the shipped suite, read once on first use. */
export const shippedTwoLock = (): TwoLock => (shipped ??= twoLockFor(loadCryptoSuite()))

/** A new private key for one long-lived lock, made by the registry's driver for the algorithm. */
export function newLockKey(alg: string): KeyObject {
  if (!algorithmsOf(loadCryptoSuite(), JOB).includes(alg))
    refuse(`The ${JOB} job does not sign with ${alg}.`)
  return signDriver(alg).newKey().privateKey
}

/** The key record (FR-48) of a lock key: its key id, algorithm, public key, generation and dates. */
export function keyRecordOf(
  alg: string,
  key: KeyObject,
  dates: { generation: string; validFrom: string; validTo?: string },
): KeyRecord {
  const pub = encodePublicKey(alg, key)
  const kid = keyIdOf(alg, Buffer.from(pub, 'base64url'))
  return { kid, alg: alg as KeyRecord['alg'], pub, ...dates }
}

/** A SigningKey for one lock key held in this process (a test key or a kit key). */
export const lockSigningKey = (alg: string, key: KeyObject, generation: string): SigningKey =>
  localSigningKey(alg, key, generation)
