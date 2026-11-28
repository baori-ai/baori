import type { Entries } from '@baori/contract'

import {
  badDeliveries,
  badDeliveryName,
  badDeliveryUrl,
  deliveryCredentials,
  deliverySecretValue,
  duplicateDelivery,
  reservedDeliverySecret,
  sharedDeliverySecret,
} from '../../errors/config/deliveries.js'
import type { BaoriConfig } from '../../project/define-config.js'

type Deliveries = NonNullable<Entries['deliveries']>

const nameGrammar = /^[a-z][a-z0-9-]*$/u
const secretGrammar = /^[A-Z][A-Z0-9_]*$/u
const urlGrammar = /^https:\/\/[a-z0-9][a-z0-9.-]*(:[0-9]{1,5})?(\/[A-Za-z0-9._~%/?&=+-]*)?$/u

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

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
  if (!urlGrammar.test(url) || url.length > 2048) {
    throw badDeliveryUrl(name, 'has a host or path outside what a delivery url may hold')
  }
}

function checkedAddress(name: string, address: unknown): { url: string; secret: string } {
  if (!nameGrammar.test(name) || name.length > 64) throw badDeliveryName(name)
  if (!isRecord(address)) throw badDeliveries(`${JSON.stringify(name)} is not an object`)
  if (Object.keys(address).sort().join() !== 'secret,url') {
    throw badDeliveries(`${JSON.stringify(name)} must hold exactly url and secret`)
  }
  urlProblem(name, address.url)
  const secret = address.secret
  if (typeof secret !== 'string' || !secretGrammar.test(secret) || secret.length > 128) {
    throw deliverySecretValue(name)
  }
  if (secret.startsWith('BAORI_')) throw reservedDeliverySecret(name)
  return { url: address.url as string, secret }
}

/**
 * The delivery addresses baori.config.ts declares, checked, in sorted name order; none when it
 * declares none, so a project without them compiles entries.json as before.
 */
export function deliveriesOf(config: BaoriConfig | undefined): Deliveries | undefined {
  const block: unknown = config?.deliveries
  if (block === undefined) return undefined
  if (!isRecord(block)) throw badDeliveries('it is not an object')
  const names = Object.keys(block).sort((a, b) => a.localeCompare(b, 'en'))
  const byUrl = new Map<string, string>()
  const bySecret = new Map<string, string>()
  const checked: Deliveries = {}
  for (const name of names) {
    const address = checkedAddress(name, block[name])
    const sameUrl = byUrl.get(address.url)
    if (sameUrl !== undefined) throw duplicateDelivery(sameUrl, name)
    const sameSecret = bySecret.get(address.secret)
    if (sameSecret !== undefined) throw sharedDeliverySecret(sameSecret, name)
    byUrl.set(address.url, name)
    bySecret.set(address.secret, name)
    checked[name] = address
  }
  return checked
}
