import { caller, type Transport } from '../api.js'
import { KeyHold, keyHold } from '../key-hold.js'

/** A guard whose answer is not a crypto report, so nothing is drawn from it. */
export const NOT_CRYPTO = 'The guard did not give the crypto report.'

/** The words the page and `baori crypto` both use for the cases the data leaves empty. */
export const CRYPTO_WORDS = {
  noAgreement: 'not yet seen',
  noPostQuantum: 'TLS 1.2, no post-quantum',
  noSpare: 'no spare yet',
  none: 'none',
} as const

export interface CryptoJob {
  readonly job: string
  readonly algorithm: string
}
export interface CryptoStillAccepted extends CryptoJob {
  readonly endDate: string
}
export interface CryptoVendor {
  readonly name: string
  readonly algorithm: string
  readonly kind: string
  readonly inUse: boolean
}
export interface CryptoConnection {
  readonly destination: string
  readonly class: string
  readonly tlsVersion: string
  readonly keyExchange: string
  readonly postQuantum: boolean
  readonly observedAt: string
}
export interface CryptoKey {
  readonly purpose: string
  readonly keyId: string
  readonly algorithm: string
  readonly generation: string
  readonly validFrom: string
  readonly announceAt: string | null
  readonly validTo: string | null
  readonly nextChangeDue: string | null
  readonly overdue: boolean
}

/** The shape of GET /api/crypto: the one crypto-report shape `baori crypto` prints too. Key ids, never key material. */
export interface CryptoReport {
  readonly suite: string
  readonly floor: string
  readonly effectiveFloor: string
  readonly jobs: readonly CryptoJob[]
  readonly stillAccepted: readonly CryptoStillAccepted[]
  readonly vendorSchemes: readonly CryptoVendor[]
  readonly spare: null
  readonly spareText: string
  readonly connections: readonly CryptoConnection[]
  readonly keys: readonly CryptoKey[]
  readonly relock: {
    readonly running: boolean
    readonly keyId: string | null
    readonly remaining: number
  }
  readonly singleLockRecords: number
  readonly keyStore: { readonly backend: string; readonly persistent: boolean }
  readonly strict: { readonly floor: string | null; readonly requestLocks: number }
  readonly generatedAt: string
}

const listsOf = (report: Partial<Record<keyof CryptoReport, unknown>>): boolean =>
  [report.jobs, report.stillAccepted, report.vendorSchemes, report.connections, report.keys].every(
    (list) => Array.isArray(list),
  )

const isReport = (value: unknown): value is CryptoReport => {
  if (typeof value !== 'object' || value === null) return false
  const report = value as Partial<Record<keyof CryptoReport, unknown>>
  return (
    typeof report.suite === 'string' &&
    typeof report.effectiveFloor === 'string' &&
    typeof report.keyStore === 'object' &&
    typeof report.strict === 'object' &&
    listsOf(report)
  )
}

/** The crypto report's API: one read-only call. */
export interface CryptoApi {
  readonly report: () => Promise<CryptoReport>
}

export function createCryptoApi(transport: Transport, hold: KeyHold = new KeyHold()): CryptoApi {
  const call = caller(transport, hold)
  return {
    report: async () => {
      const report = await call<unknown>('/api/crypto')
      if (!isReport(report)) throw new Error(NOT_CRYPTO)
      return report
    },
  }
}

/** guardCrypto is the crypto report's API on the guard the console is served by. */
export const guardCrypto = (): CryptoApi =>
  createCryptoApi((url, init) => fetch(url, init), keyHold())

/** What one connection agreed, in the words the page shows: a vendor link without post-quantum says so plainly. */
export const agreedOf = (connection: CryptoConnection): string =>
  connection.tlsVersion === '1.2' && !connection.postQuantum
    ? CRYPTO_WORDS.noPostQuantum
    : `TLS ${connection.tlsVersion}, ${connection.keyExchange}${
        connection.postQuantum ? ', post-quantum' : ', no post-quantum'
      }`

/** The date a person reads, the day part of a timestamp. */
export const dayOf = (stamp: string | null): string =>
  stamp === null ? CRYPTO_WORDS.none : stamp.slice(0, 10)

/** Where a key stands in its rotation, in words. */
export const rotationOf = (key: CryptoKey): string =>
  key.nextChangeDue === null
    ? 'no change scheduled'
    : `${key.overdue ? 'overdue, was due' : 'next change due'} ${dayOf(key.nextChangeDue)}`

/** The re-lock sweep in one sentence. */
export const relockOf = (relock: CryptoReport['relock']): string =>
  relock.running
    ? `re-lock running onto ${relock.keyId ?? 'the newest key'}, ${String(relock.remaining)} left`
    : 'no re-lock running'
