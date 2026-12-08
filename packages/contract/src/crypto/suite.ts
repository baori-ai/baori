/**
 * The Node suite loader (FR-42). It reads the package's own crypto/crypto-suite.json, never a copy, an environment
 * variable or a peer's value, and checks it the way the Go loader does: every job present, every algorithm one Baori
 * has a driver for, no stillAccepted entry without an end date, and the floor not above the suite version.
 */
import { readFileSync } from 'node:fs'

import { jobs } from './job-names.js'
import type { CryptoSuite, Job, StillAccepted } from './types.js'

/** A crypto refusal: one sentence naming the job and, when known, the key id. Never key material or a value. */
export class CryptoRefusal extends Error {
  readonly job: Job
  readonly kid?: string
  constructor(job: Job, sentence: string, kid?: string) {
    super(sentence)
    this.name = 'CryptoRefusal'
    this.job = job
    if (kid !== undefined) this.kid = kid
  }
}

/** The algorithms of the release build. The test-only swap-drill driver is never one of them. */
export const productionAlgorithms: readonly string[] = [
  'ecdsa-p256-sha256',
  'ml-dsa-65',
  'aes-256-gcm',
  'aes-256-gcm-untagged',
  'hmac-sha256',
  'hkdf-sha256',
  'sha256',
  'x25519-mlkem768',
]

const isProduction = (name: string): boolean => productionAlgorithms.includes(name)

const VERSION = /^(\d{4})\.(0?[1-9]|1[0-2])$/u
const DATE = /^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$/u
const PERIOD = /^[1-9]\d{0,3}d$/u

const parseVersion = (text: string): [number, number] | undefined => {
  const found = VERSION.exec(text)
  return found === null ? undefined : [Number(found[1]), Number(found[2])]
}

/** Compares two suite versions (YYYY.MM) as two integers: negative when a is older, so 2027.1 is newer than 2026.12. */
export function compareVersions(a: string, b: string): number {
  const [left, right] = [parseVersion(a), parseVersion(b)]
  if (left === undefined || right === undefined) {
    throw new RangeError('A suite version must be YYYY.MM, such as 2026.12.')
  }
  return left[0] - right[0] || left[1] - right[1]
}

/** The algorithms a job names in the suite, the + list of signing.longLived split in file order. */
export function algorithmsOf(suite: CryptoSuite, job: Job): string[] {
  const named: Record<Job, unknown> = {
    transit: suite.transit.keyExchange,
    'signing.longLived': suite.signing.longLived,
    'signing.request': suite.signing.request,
    sealing: suite.sealing.cipher,
    mac: suite.mac,
    keyedDigest: suite.keyedDigest,
    kdf: suite.kdf,
    digest: suite.digest,
  }
  const value = named[job]
  return typeof value === 'string' && value !== '' ? value.split('+') : []
}

const unregistered = (job: Job, name: string): string =>
  name === 'swap-drill'
    ? `The crypto suite names swap-drill for ${job}, but release builds carry no swap-drill driver; use the shipped suite.`
    : `The crypto suite names ${name} for ${job}, which has no driver; name a registered algorithm.`

/** Shape problems: a missing job or part. JSON Schema refuses the same; the loader must not trust a copy of it. */
function shapeProblems(suite: CryptoSuite): string[] {
  const s = suite as Partial<Record<keyof CryptoSuite, unknown>>
  const parts = [s.transit, s.signing, s.sealing, s.rotation]
  if (parts.some((part) => typeof part !== 'object' || part === null)) {
    return ['The crypto suite is missing transit, signing, sealing or rotation; add every part.']
  }
  const missing = jobs.filter((job) => algorithmsOf(suite, job).length === 0)
  return missing.map((job) => `The crypto suite is missing the ${job} job; name its algorithm.`)
}

function versionProblems(suite: CryptoSuite): string[] {
  if (parseVersion(suite.suite) === undefined || parseVersion(suite.floor) === undefined) {
    return ['The crypto suite and floor versions must be YYYY.MM, such as 2026.12.']
  }
  return compareVersions(suite.floor, suite.suite) > 0
    ? [
        `The crypto suite floor ${suite.floor} is above its version ${suite.suite}; lower the floor.`,
      ]
    : []
}

function settingProblems(suite: CryptoSuite): string[] {
  const problems: string[] = []
  if (suite.transit.minTls !== '1.3') problems.push('The crypto suite minTls must be 1.3.')
  if (!PERIOD.test(suite.rotation.serverKey) || !PERIOD.test(suite.rotation.memoryKey)) {
    problems.push('The crypto suite rotation periods must be days, such as 90d.')
  }
  return problems
}

/**
 * Problems with the stillAccepted entries at the day today (YYYY-MM-DD). With pastDates, a past end date fails: that
 * is the CI end-date check only. The loader never passes it, so a passed date cannot stop a deployed server.
 */
export function endDateProblems(suite: CryptoSuite, today: string, pastDates = true): string[] {
  const given: unknown = suite.stillAccepted
  const entries = (Array.isArray(given) ? given : [undefined]) as (
    Partial<StillAccepted> | undefined
  )[]
  return entries.flatMap((entry) => {
    const { job, algorithm = '', endDate = '' } = entry ?? {}
    if (job === undefined || !jobs.includes(job) || !DATE.test(endDate)) {
      return [
        'A stillAccepted entry needs a job, an algorithm and an endDate (YYYY-MM-DD); add them.',
      ]
    }
    return pastDates && endDate < today
      ? [
          `${algorithm} for ${job} was accepted only until ${endDate}; remove it from stillAccepted.`,
        ]
      : []
  })
}

/**
 * Every problem with a suite at the day today, each one sentence; empty when it is valid. registered says whether a
 * driver exists for a name, so a test-only suite can name the swap-drill driver.
 */
export function suiteProblems(
  suite: CryptoSuite,
  today: string,
  registered: (name: string) => boolean = isProduction,
): string[] {
  const shape = shapeProblems(suite)
  if (shape.length > 0) return shape
  const names = jobs.flatMap((job) => algorithmsOf(suite, job).map((name) => [job, name] as const))
  const spare = suite.spare === null ? [] : [['signing.longLived', suite.spare] as const]
  const old = (Array.isArray(suite.stillAccepted) ? suite.stillAccepted : []).map(
    (entry) => [entry.job, entry.algorithm] as const,
  )
  return [
    ...[...names, ...spare, ...old]
      .filter(([, name]) => !registered(name))
      .map(([job, name]) => unregistered(job, name)),
    ...versionProblems(suite),
    ...settingProblems(suite),
    ...endDateProblems(suite, today, false),
  ]
}

/** Parses and checks suite text, throwing a CryptoRefusal with the first problem. For tests and the drill. */
export function parseCryptoSuite(
  text: string,
  today: string,
  registered?: (name: string) => boolean,
): Readonly<CryptoSuite> {
  const suite = JSON.parse(text) as CryptoSuite
  const [first] = suiteProblems(suite, today, registered)
  if (first !== undefined) throw new CryptoRefusal('signing.request', first)
  return Object.freeze(suite)
}

/** The path of the shipped suite, inside this package. */
const suiteFile: URL = new URL('../../crypto/crypto-suite.json', import.meta.url)

/** Reads and checks the package's own crypto-suite.json; throws CryptoRefusal when it is not valid. */
export function loadCryptoSuite(): Readonly<CryptoSuite> {
  return parseCryptoSuite(readFileSync(suiteFile, 'utf8'), new Date().toISOString().slice(0, 10))
}

/** The CI end-date check (FR-5): reports each past stillAccepted entry and gives the exit code. */
export function endDateCheck(today: string, report: (line: string) => void): number {
  const problems = endDateProblems(
    JSON.parse(readFileSync(suiteFile, 'utf8')) as CryptoSuite,
    today,
  )
  for (const line of problems) report(line)
  return problems.length === 0 ? 0 : 1
}
