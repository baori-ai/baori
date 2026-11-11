import type { RateLimit } from '@baori/contract'

import { badRepeatWindow } from '../errors/config/webhooks.js'
import { badRateLimit } from '../errors/entries.js'

const SHAPE = /^([1-9][0-9]*)\/(sec|min|hour|day)$/

/** Reads a fixed window such as 60/min: a whole count per sec, min, hour or day. */
export function parseRateLimit(text: string): RateLimit {
  const found = SHAPE.exec(text)
  if (found === null) throw badRateLimit(text)
  return { count: Number(found[1]), per: found[2] as RateLimit['per'] }
}

const WINDOW = /^([1-9][0-9]*) (minute|hour|day)s?$/
const SECONDS = { minute: 60, hour: 3_600, day: 86_400 } as const

/** Reads a repeat window such as '12 hours' or '3 days' as whole seconds. */
export function parseRepeatWindow(text: string): number {
  const found = WINDOW.exec(text)
  if (found === null) throw badRepeatWindow(text)
  return Number(found[1]) * SECONDS[found[2] as keyof typeof SECONDS]
}
