import type { RateLimit } from '@baori/contract'

import { badRateLimit } from '../errors/entries.js'

const SHAPE = /^([1-9][0-9]*)\/(sec|min|hour|day)$/

/** Reads a fixed window such as 60/min: a whole count per sec, min, hour or day. */
export function parseRateLimit(text: string): RateLimit {
  const found = SHAPE.exec(text)
  if (found === null) throw badRateLimit(text)
  return { count: Number(found[1]), per: found[2] as RateLimit['per'] }
}
