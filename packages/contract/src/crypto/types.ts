/**
 * The types of the Node crypto seam (FR-42, FR-50, FR-57, FR-58). Code asks for a job, never an algorithm: the
 * algorithm of each job comes from crypto/crypto-suite.json. No type here can hold key material except the KeyObject
 * a caller already has, and none prints it.
 */
import type { KeyObject } from 'node:crypto'

/** The security jobs of the suite, as crypto-suite.json names them. */
export const jobs = [
  'transit',
  'signing.longLived',
  'signing.request',
  'sealing',
  'mac',
  'keyedDigest',
  'kdf',
  'digest',
] as const

/** One security job. */
export type Job = (typeof jobs)[number]

/** One old algorithm still accepted for reading old data, until its end date (YYYY-MM-DD). */
export interface StillAccepted {
  job: Job
  algorithm: string
  endDate: string
}

/** crypto-suite.json as it is written: the same field names as the file (FR-1, FR-41). */
export interface CryptoSuite {
  suite: string
  floor: string
  transit: { keyExchange: string; minTls: string }
  /** longLived joins the required algorithms with +, in order. */
  signing: { longLived: string; request: string }
  sealing: { cipher: string }
  mac: string
  keyedDigest: string
  kdf: string
  digest: string
  spare: string | null
  stillAccepted: StillAccepted[]
  rotation: { serverKey: string; memoryKey: string }
}

/** One signature of a DSSE envelope: the key id and the base64 signature (FR-48). */
export interface Signature {
  keyid: string
  sig: string
}

/** A key that signs without handing out its private part: a local key, a presence helper or a CI key. */
export interface SigningKey {
  kid: string
  alg: string
  generation: string
  sign: (data: Uint8Array) => Promise<Uint8Array>
}

/** A public key as it travels (FR-48): SPKI DER for ECDSA, the raw 1952 bytes for ML-DSA-65, base64url. */
export interface KeyRecord {
  kid: string
  alg: 'ecdsa-p256-sha256' | 'ml-dsa-65'
  pub: string
  generation: string
  validFrom: string
  validTo?: string
}

/** A secret key by its id, for sealing, stamps and key splitting. */
export interface SecretKeyRef {
  kid: string
  key: KeyObject
}

/** What open found: the plaintext and whether the caller must seal it again (old format, old key or old cipher). */
export interface Opened {
  plaintext: Uint8Array
  legacy: boolean
  cipherId: number
  kid: string
  stale: boolean
}

/** The customer setting `crypto` in defineConfig (FR-57). It may only be stricter than the suite (D179). */
export interface CryptoSetting {
  floor?: string
  requestLocks?: 1 | 2
  longLivedLocks?: 2
  jobs?: Partial<Record<Job, string>>
  transit?: { minTls?: '1.3'; keyExchange?: string }
  rotation?: { serverKey?: string; memoryKey?: string }
  stillAccepted?: []
}

/** One refused weaker setting: the line, one sentence and the allowed values. */
export interface StricterRefusal {
  path: string
  sentence: string
  allowed: string
}

/** What plan.json `crypto` carries once a stricter setting is accepted. */
export interface CompiledCrypto {
  floor?: string
  requestLocks?: 1 | 2
  rotation?: { serverKey?: string; memoryKey?: string }
}

/** The answer of checkStricter. */
export interface StricterResult {
  ok: boolean
  refusals: StricterRefusal[]
  compiled?: CompiledCrypto
}

/** One connection as it was really agreed (FR-23). */
export interface ReportConnection {
  destination: string
  class: 'baori' | 'vendor'
  tlsVersion: string
  keyExchange: string
  postQuantum: boolean
  observedAt: string
}

/** One key generation by id and dates, never material. */
export interface ReportKey {
  purpose: 'server-signing' | 'memory-seal' | 'link-seal' | 'held-seal'
  keyId: string
  algorithm: string
  generation: string
  validFrom: string
  announceAt: string | null
  validTo: string | null
  nextChangeDue: string | null
  overdue: boolean
}

/** The crypto report (FR-58, crypto/crypto-report.schema.json): algorithms, key ids, dates and counts only. */
export interface CryptoReport {
  suite: string
  floor: string
  effectiveFloor: string
  jobs: { job: Job; algorithm: string }[]
  stillAccepted: StillAccepted[]
  vendorSchemes: { name: string; algorithm: string; kind: 'vendor' | 'protocol'; inUse: boolean }[]
  spare: null
  spareText: 'no spare yet'
  /** Empty reads as "no agreement yet". */
  connections: ReportConnection[]
  keys: ReportKey[]
  relock: { running: boolean; keyId: string | null; remaining: number }
  singleLockRecords: number
  keyStore: { backend: 'filestore' | 'awssm' | 'memory'; persistent: boolean }
  strict: { floor: string | null; requestLocks: 1 | 2 }
  generatedAt: string
}
