import type { Entries } from '@baori/contract'

import {
  badDeliveries,
  badDeliveryName,
  badDeliveryUrl,
  badPreviousPair,
  badPreviousUntil,
  deliveryCredentials,
  deliverySecretValue,
  duplicateDelivery,
  reservedDeliverySecret,
  reservedPreviousSecret,
  samePreviousSecret,
  sharedDeliverySecret,
  sharedPreviousSecret,
} from '../../errors/config/deliveries.js'
import type { BaoriConfig } from '../../project/define-config.js'

type Deliveries = NonNullable<Entries['deliveries']>

const nameGrammar = /^[a-z][a-z0-9-]*$/u
const secretGrammar = /^[A-Z][A-Z0-9_]*$/u
const dateTimeGrammar = /^\d{4}-\d{2}-\d{2}[Tt]\d{2}:\d{2}:\d{2}(\.\d+)?([Zz]|[+-]\d{2}:\d{2})$/u
const maxRotationMs = 30 * 24 * 60 * 60 * 1000
const urlGrammar = /^https:\/\/[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?(\/[A-Za-z0-9._~%/?&=+-]*)?$/u

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

/** Private IPv4 ranges as [first octet, lowest second octet, highest second octet]. */
type Range = readonly [number, number, number]
const privateRanges: readonly Range[] = [
  [0, 0, 255],
  [10, 0, 255],
  [127, 0, 255],
  [169, 254, 254],
  [172, 16, 31],
  [192, 168, 168],
  [100, 64, 127],
]

/** Whether a host names this machine or a private network; the url parser has made odd IPv4 forms dotted. */
function isPrivateHost(host: string): boolean {
  if (host === 'localhost' || host.endsWith('.localhost') || host.startsWith('[')) return true
  const dotted = /^(\d+)\.(\d+)\.\d+\.\d+$/u.exec(host)
  if (dotted === null) return false
  const [first, second] = [Number(dotted[1]), Number(dotted[2])]
  return privateRanges.some(([a, from, to]) => a === first && second >= from && second <= to)
}

/** Why a url is refused, or undefined when it is fine. Credentials are told apart from the rest. */
function urlProblem(name: string, url: unknown): void {
  if (typeof url !== 'string') throw badDeliveryUrl(name, 'is not text')
  let parsed: URL
  try {
    parsed = new URL(url)
  } catch {
    throw badDeliveryUrl(name, 'is not a url')
  }
  if (parsed.username !== '' || parsed.password !== '') throw deliveryCredentials(name)
  if (parsed.protocol !== 'https:') throw badDeliveryUrl(name, 'is not https')
  if (isPrivateHost(parsed.hostname)) {
    throw badDeliveryUrl(
      name,
      'names this machine or a private network, which a delivery cannot reach',
    )
  }
  if (!urlGrammar.test(url) || url.length > 2048) {
    throw badDeliveryUrl(name, 'has a host or path outside what a delivery url may hold')
  }
}

type Address = Deliveries[string]

/** The previousUntil in milliseconds, refused when it is not a date-time, is past, or is over 30 days ahead. */
function untilMs(name: string, until: unknown, now: number): void {
  if (typeof until !== 'string' || !dateTimeGrammar.test(until)) {
    throw badPreviousUntil(name, 'is not an ISO date-time')
  }
  const at = Date.parse(until)
  if (Number.isNaN(at)) throw badPreviousUntil(name, 'is not an ISO date-time')
  if (at <= now) throw badPreviousUntil(name, 'is not in the future')
  if (at - now > maxRotationMs) throw badPreviousUntil(name, 'is more than 30 days ahead')
}

function checkedPrevious(name: string, address: Record<string, unknown>, now: number): void {
  const previous = address.previousSecret
  if (typeof previous !== 'string' || !secretGrammar.test(previous) || previous.length > 128) {
    throw deliverySecretValue(name)
  }
  if (previous.startsWith('BAORI_')) throw reservedPreviousSecret(name)
  if (previous === address.secret) throw samePreviousSecret(name)
  untilMs(name, address.previousUntil, now)
}

function checkedKeys(name: string, address: Record<string, unknown>): boolean {
  const keys = Object.keys(address)
  const known = ['previousSecret', 'previousUntil', 'secret', 'url']
  if (!keys.every((key) => known.includes(key)) || !('url' in address) || !('secret' in address)) {
    throw badDeliveries(
      `${JSON.stringify(name)} must hold url and secret, and may add previousSecret with previousUntil`,
    )
  }
  const rotating = 'previousSecret' in address || 'previousUntil' in address
  if (rotating && !('previousSecret' in address && 'previousUntil' in address)) {
    throw badPreviousPair(name)
  }
  return rotating
}

function checkedAddress(name: string, address: unknown, now: number): Address {
  if (!nameGrammar.test(name) || name.length > 64) throw badDeliveryName(name)
  if (!isRecord(address)) throw badDeliveries(`${JSON.stringify(name)} is not an object`)
  const rotating = checkedKeys(name, address)
  urlProblem(name, address.url)
  const secret = address.secret
  if (typeof secret !== 'string' || !secretGrammar.test(secret) || secret.length > 128) {
    throw deliverySecretValue(name)
  }
  if (secret.startsWith('BAORI_')) throw reservedDeliverySecret(name)
  const checked: Address = { url: address.url as string, secret }
  if (!rotating) return checked
  checkedPrevious(name, address, now)
  return {
    ...checked,
    previousSecret: address.previousSecret as string,
    previousUntil: address.previousUntil as string,
  }
}

interface Seen {
  readonly byUrl: Map<string, string>
  readonly bySecret: Map<string, string>
}

/** Refuses an address whose url or secret another address already holds, and records it. */
function noClash(seen: Seen, name: string, address: Address): void {
  const sameUrl = seen.byUrl.get(address.url)
  if (sameUrl !== undefined) throw duplicateDelivery(sameUrl, name)
  const sameSecret = seen.bySecret.get(address.secret)
  if (sameSecret !== undefined) throw sharedDeliverySecret(sameSecret, name)
  const { previousSecret } = address
  if (previousSecret !== undefined) {
    const sharedPrevious = seen.bySecret.get(previousSecret)
    if (sharedPrevious !== undefined) throw sharedPreviousSecret(sharedPrevious, name)
    seen.bySecret.set(previousSecret, name)
  }
  seen.byUrl.set(address.url, name)
  seen.bySecret.set(address.secret, name)
}

/**
 * The delivery addresses baori.config.ts declares, checked, in sorted name order; none when it
 * declares none, so a project without them compiles entries.json as before.
 */
export function deliveriesOf(
  config: BaoriConfig | undefined,
  clock: () => Date = () => new Date(),
): Deliveries | undefined {
  const block: unknown = config?.deliveries
  if (block === undefined) return undefined
  if (!isRecord(block)) throw badDeliveries('it is not an object')
  const names = Object.keys(block).sort((a, b) => a.localeCompare(b, 'en'))
  const seen = { byUrl: new Map<string, string>(), bySecret: new Map<string, string>() }
  const checked: Deliveries = {}
  const now = clock().getTime()
  for (const name of names) {
    const address = checkedAddress(name, block[name], now)
    noClash(seen, name, address)
    checked[name] = address
  }
  return checked
}
