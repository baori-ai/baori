/**
 * The customer crypto setting check (FR-57, D179). The `crypto` setting in defineConfig may only be stricter than the
 * shipped suite: a higher floor, two locks on request signatures, shorter key change periods. Every weaker setting is
 * refused when the configuration loads, with one sentence naming the line and the allowed values.
 */
import { jobs } from './job-names.js'
import { algorithmsOf, compareVersions, loadCryptoSuite } from './suite.js'
import type {
  CompiledCrypto,
  CryptoSetting,
  CryptoSuite,
  Job,
  StricterRefusal as Refusal,
  StricterResult,
} from './types.js'

const VERSION = /^\d{4}\.(0?[1-9]|1[0-2])$/u
const PERIOD = /^([1-9]\d{0,3})d$/u
const KNOWN = [
  'floor',
  'requestLocks',
  'longLivedLocks',
  'jobs',
  'transit',
  'rotation',
  'stillAccepted',
]
type Lines = Record<string, unknown>

const no = (path: string, sentence: string, allowed: string): Refusal[] => [
  { path: `crypto.${path}`, sentence, allowed },
]
const show = (value: unknown): string =>
  typeof value === 'string' || typeof value === 'number' ? String(value) : 'that value'
const record = (value: unknown): Lines =>
  typeof value === 'object' && value !== null && !Array.isArray(value) ? (value as Lines) : {}
const days = (text: unknown): number =>
  Number(PERIOD.exec(typeof text === 'string' ? text : '')?.[1] ?? Number.NaN)

function floorRefusals(floor: unknown, suite: CryptoSuite): Refusal[] {
  if (floor === undefined) return []
  const [low, high] = [suite.floor, suite.suite]
  const range = `${low} up to ${high}`
  if (typeof floor !== 'string' || !VERSION.test(floor)) {
    return no('floor', `The crypto floor must be a version such as ${low}.`, range)
  }
  if (compareVersions(floor, low) < 0) {
    return no('floor', `The crypto floor ${floor} is lower than the release floor ${low}.`, range)
  }
  const above = compareVersions(floor, high) > 0
  return above ? no('floor', `The crypto floor ${floor} is above this release ${high}.`, range) : []
}

function lockRefusals(setting: CryptoSetting, suite: CryptoSuite): Refusal[] {
  const [request, long]: unknown[] = [setting.requestLocks, setting.longLivedLocks]
  const needed = String(algorithmsOf(suite, 'signing.longLived').length)
  const longOk = long === undefined || (typeof long === 'number' && long >= Number(needed))
  return [
    ...(request === undefined || request === 1 || request === 2
      ? []
      : no('requestLocks', `The crypto requestLocks ${show(request)} must be 1 or 2.`, '1 or 2')),
    ...(longOk
      ? []
      : no('longLivedLocks', 'The crypto setting turns a long-lived lock off.', needed)),
  ]
}

function jobRefusals(given: unknown, suite: CryptoSuite): Refusal[] {
  return Object.entries(record(given)).flatMap(([name, value]): Refusal[] => {
    const path = `jobs.${name}`
    if (!(jobs as readonly string[]).includes(name)) {
      return no(path, `The crypto job ${name} is not a job of the suite.`, jobs.join(', '))
    }
    const own = algorithmsOf(suite, name as Job).join('+')
    if (value === undefined || value === null || value === '') {
      return no(path, `The crypto setting removes the ${name} job.`, own)
    }
    return value === own
      ? []
      : no(path, `The crypto job ${name} names ${show(value)}, outside the suite.`, own)
  })
}

function transitRefusals(given: unknown, suite: CryptoSuite): Refusal[] {
  const { minTls, keyExchange } = record(given)
  const own = suite.transit.keyExchange
  return [
    ...(minTls === undefined || minTls === '1.3'
      ? []
      : no('transit.minTls', `The crypto minTls ${show(minTls)} is below 1.3.`, '1.3')),
    ...(keyExchange === undefined || keyExchange === own
      ? []
      : no('transit.keyExchange', `The crypto keyExchange is not the suite's ${own}.`, own)),
  ]
}

function rotationRefusals(given: unknown, suite: CryptoSuite): Refusal[] {
  const lines = record(given)
  return (['serverKey', 'memoryKey'] as const).flatMap((name): Refusal[] => {
    const [value, limit] = [lines[name], suite.rotation[name]]
    const [path, allowed] = [`rotation.${name}`, `${limit} or shorter`]
    if (value === undefined) return []
    if (Number.isNaN(days(value))) {
      return no(path, `The crypto ${name} change period must be days, such as ${limit}.`, allowed)
    }
    const longer = days(value) > days(limit)
    return longer
      ? no(path, `The crypto ${name} period ${show(value)} is longer than ${limit}.`, allowed)
      : []
  })
}

function otherRefusals(setting: CryptoSetting): Refusal[] {
  const given: unknown = setting.stillAccepted
  const added = given !== undefined && !(Array.isArray(given) && given.length === 0)
  const unknown = Object.keys(setting).filter((key) => !KNOWN.includes(key))
  return [
    ...(added ? no('stillAccepted', 'The crypto setting adds a stillAccepted entry.', '[]') : []),
    ...unknown.flatMap((key) => no(key, `The crypto line ${key} is not known.`, KNOWN.join(', '))),
  ]
}

/** Checks a customer crypto setting against the suite: ok only when no line is weaker (FR-57, D179). */
export function checkStricter(
  setting: CryptoSetting,
  suite: CryptoSuite = loadCryptoSuite(),
): StricterResult {
  const refusals = [
    ...floorRefusals(setting.floor, suite),
    ...lockRefusals(setting, suite),
    ...jobRefusals(setting.jobs, suite),
    ...transitRefusals(setting.transit, suite),
    ...rotationRefusals(setting.rotation, suite),
    ...otherRefusals(setting),
  ]
  if (refusals.length > 0) return { ok: false, refusals }
  const compiled: CompiledCrypto = {}
  if (setting.floor !== undefined) compiled.floor = setting.floor
  if (setting.requestLocks === 2) compiled.requestLocks = 2
  if (setting.rotation !== undefined) compiled.rotation = { ...setting.rotation }
  return { ok: true, refusals, compiled }
}
