import type { Auth, RateLimit } from '@baori/contract'

import { badGroup, openWithoutPublic, publicRateLimit } from '../errors/entries.js'
import { parseRateLimit } from './rate-limit.js'
import type { GroupSettings, Recorded } from './recorder.js'

const NAME = /^[a-z][a-z0-9-]*$/

/** What a group may set: a path prefix, who may call, and a fixed window per key. */
export interface GroupOptions {
  readonly prefix?: string
  readonly by?: string
  readonly rateLimit?: string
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
  return {
    ...(prefix === undefined ? {} : { prefix }),
    by: checkedBy(by),
    ...(rateLimit === undefined ? {} : { rateLimit }),
  }
}

/** How a route is reached once its group is applied: its auth, whether it is open, and its window. */
export interface Access {
  readonly auth: Auth
  readonly public: boolean
  readonly rateLimit?: RateLimit
}

function authOf(route: Pick<Recorded, 'open'>, by: string): Auth {
  if (route.open) return { kind: 'none' }
  return by.startsWith('api-key:') ? { kind: 'api-key', scope: by.slice(8) } : { kind: 'api-key' }
}

/** Settles who may call a route, refusing an open route without .public() or with a rate limit. */
export function accessOf(route: Pick<Recorded, 'group' | 'open'>, where: string): Access {
  const by = route.group?.by ?? 'api-key'
  if (by === 'none' && !route.open) throw openWithoutPublic(where)
  const text = route.group?.rateLimit
  if (text === undefined) return { auth: authOf(route, by), public: route.open }
  if (route.open) throw publicRateLimit(where)
  return { auth: authOf(route, by), public: false, rateLimit: parseRateLimit(text) }
}
