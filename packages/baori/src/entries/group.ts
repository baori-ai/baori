import type { Auth, RateLimit } from '@baori/contract'

import { badBurst } from '../errors/config/webhooks.js'
import { badGroup, openWithoutPublic, publicRateLimit } from '../errors/entries.js'
import { parseRateLimit } from './rate-limit.js'
import type { GroupSettings, Recorded } from './recorder.js'

const NAME = /^[a-z][a-z0-9-]*$/

/**
 * What a group may set: a path prefix, who may call, and a token bucket per caller: rateLimit
 * refills count tokens per span, and burst, at least the count, is how many may come at once.
 */
export interface GroupOptions {
  readonly prefix?: string
  readonly by?: string
  readonly rateLimit?: string
  readonly burst?: number
}

function checkedBurst(
  burst: number | undefined,
  rateLimit: string | undefined,
): number | undefined {
  if (burst === undefined) return undefined
  const count = rateLimit === undefined ? undefined : parseRateLimit(rateLimit).count
  if (count === undefined || !Number.isInteger(burst) || burst < count) {
    throw badBurst(burst, rateLimit ?? 'none')
  }
  return burst
}

function checkedBy(by: string): string {
  if (by === 'api-key' || by === 'none') return by
  const scope = by.startsWith('api-key:') ? by.slice(8) : ''
  if (!NAME.test(scope)) throw badGroup(`by '${by}' is not api-key, api-key:<group> or none`)
  return by
}

/** Checks a group's options and gives its settings, by api-key when it names none. */
export function groupSettings(options: GroupOptions): GroupSettings {
  const { prefix, by = 'api-key', rateLimit } = options
  if (prefix !== undefined && !NAME.test(prefix)) {
    throw badGroup(`prefix '${prefix}' must be lowercase words joined by hyphens`)
  }
  if (rateLimit !== undefined) parseRateLimit(rateLimit)
  const burst = checkedBurst(options.burst, rateLimit)
  return {
    ...(prefix === undefined ? {} : { prefix }),
    by: checkedBy(by),
    ...(rateLimit === undefined ? {} : { rateLimit }),
    ...(burst === undefined ? {} : { burst }),
  }
}

/** How a route is reached once its group is applied: its auth, whether it is open, and its window. */
export interface Access {
  readonly auth: Auth
  readonly public: boolean
  readonly rateLimit?: RateLimit
}

function authOf(route: Pick<Recorded, 'open' | 'signedWith'>, by: string): Auth {
  if (route.signedWith !== undefined) return { kind: 'signature', connection: route.signedWith }
  if (route.open) return { kind: 'none' }
  return by.startsWith('api-key:') ? { kind: 'api-key', scope: by.slice(8) } : { kind: 'api-key' }
}

function limitOf(group: GroupSettings | undefined, text: string): RateLimit {
  const limit = parseRateLimit(text)
  return group?.burst === undefined ? limit : { ...limit, burst: group.burst }
}

/**
 * Settles who may call a route, refusing an open route without .public() or with a rate limit. A
 * signed webhook takes only its group's rate limit: its signature says who may call.
 */
export function accessOf(
  route: Pick<Recorded, 'group' | 'open' | 'signedWith'>,
  where: string,
): Access {
  const by = route.signedWith === undefined ? (route.group?.by ?? 'api-key') : 'api-key'
  if (by === 'none' && !route.open) throw openWithoutPublic(where)
  const text = route.group?.rateLimit
  if (text === undefined) return { auth: authOf(route, by), public: route.open }
  if (route.open) throw publicRateLimit(where)
  return { auth: authOf(route, by), public: false, rateLimit: limitOf(route.group, text) }
}
