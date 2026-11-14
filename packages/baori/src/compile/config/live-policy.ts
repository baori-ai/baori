import type { Connection } from '@baori/contract'

import { badSetting } from '../../errors/config/connections.js'
import { isObject } from '../../connectors/openapi/schema.js'

interface Place {
  readonly file: string
  readonly connection: string
}

type LivePolicy = NonNullable<Connection['live']>

const KEYS = ['timeout', 'retries', 'maxAnswer', 'ports', 'idempotencyHeader']
const UNIT: Readonly<Record<string, number>> = { ms: 1, s: 1000, m: 60_000, h: 3_600_000 }
const CEILING = { timeout: 300_000, retries: 5, maxAnswer: 16_777_216 }

const whole = (value: unknown, low: number, high: number): boolean =>
  Number.isInteger(value) && (value as number) >= low && (value as number) <= high

function timeoutProblem(value: unknown): string | undefined {
  const match = typeof value === 'string' ? /^(\d+)(ms|s|m|h)$/u.exec(value) : null
  const unit = match?.[2] === undefined ? undefined : UNIT[match[2]]
  if (match === null || unit === undefined) {
    return 'has live.timeout that is no duration. Write it like 10s or 2m'
  }
  const length = Number(match[1]) * unit
  if (length === 0) return 'has live.timeout 0. Give it at least 1ms, or leave it out for 30s'
  return length > CEILING.timeout ? 'has live.timeout above 5m. Keep it at 5m or below' : undefined
}

function portsProblem(value: unknown): string | undefined {
  const ports = Array.isArray(value) ? (value as unknown[]) : []
  if (ports.length === 0) return 'has live.ports that is no list of ports. Write it like [443]'
  const bad = ports.find((port) => !whole(port, 1, 65_535))
  if (bad !== undefined) {
    return `has the live port ${JSON.stringify(bad)}, outside 1 to 65535. Give a port from 1 to 65535`
  }
  return new Set(ports).size === ports.length ? undefined : 'names one live port twice'
}

const checks: Readonly<Record<string, (value: unknown) => string | undefined>> = {
  timeout: timeoutProblem,
  retries: (value) =>
    whole(value, 0, CEILING.retries)
      ? undefined
      : 'has live.retries above 5 or below 0. Give a whole number from 0 to 5',
  maxAnswer: (value) =>
    whole(value, 1, CEILING.maxAnswer)
      ? undefined
      : 'has live.maxAnswer outside 1 to 16777216 bytes. Give a size up to 16 MiB',
  ports: portsProblem,
  idempotencyHeader: (value) =>
    typeof value === 'string' && /^[A-Za-z0-9-]+$/u.test(value)
      ? undefined
      : 'has live.idempotencyHeader that is no header name. Write it like Idempotency-Key',
}

/**
 * The live call policy a connection declares under live:, checked against its bounds, or nothing
 * when it declares none so the guard keeps the safe defaults. Only a connection whose tools the
 * guard calls live may declare one.
 */
export function livePolicy(place: Place, live: unknown, callable: boolean): LivePolicy | undefined {
  if (live === undefined) return undefined
  const refuse = (problem: string): never => {
    throw badSetting(place.file, place.connection, problem)
  }
  if (!callable) refuse('has live:, but only an openapi or connector package connection takes it')
  if (!isObject(live))
    return refuse("has live: that is no object. Write it like { timeout: '10s' }")
  const unknown = Object.keys(live).find((key) => !KEYS.includes(key))
  if (unknown !== undefined) refuse(`has live.${unknown}, but live takes ${KEYS.join(', ')}`)
  for (const [key, value] of Object.entries(live)) {
    const problem = checks[key]?.(value)
    if (problem !== undefined) refuse(problem)
  }
  return structuredClone(live)
}
