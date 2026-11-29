import {
  waitForBadWithin,
  waitForWithinLong,
  waitForWithinShort,
} from '../../../errors/wait/wait-for.js'
import { kebabCase, lowerFirst } from '../../../names.js'
import type { Event } from '../../../steps/Event.js'
import { convertSchema } from '../../convert-schema.js'
import { deadlinesOf } from '../../config/deadlines.js'
import { parkThresholdOf } from '../../config/park-threshold.js'
import { compact } from '../../scope.js'
import type { Where } from '../../../errors/where.js'
import type { Request, Resolved } from '../request.js'

const UNIT_MS: Readonly<Record<string, number>> = {
  ms: 1,
  s: 1000,
  m: 60_000,
  h: 3_600_000,
  d: 86_400_000,
  w: 604_800_000,
}

/** The most a waitFor may wait: 365 days. */
const MAX_MS = 365 * 86_400_000

function millisecondsOf(where: Where, code: string): number {
  const found = /^(\d+)(ms|s|m|h|d|w)$/u.exec(code)
  if (found === null) throw waitForBadWithin(where, code)
  return Number(found[1]) * (UNIT_MS[found[2] ?? ''] ?? 0)
}

/** The wait's duration: the line's own within, else deadlines.webhook; between the park threshold and 365 days. */
function withinOf(request: Request): string {
  const { line, unit } = request
  const config = unit.project.config
  const code = line.node.within?.code ?? deadlinesOf(config).webhook
  const ms = millisecondsOf(line.where, code)
  const threshold = parkThresholdOf(config)
  if (ms < threshold * 1000) throw waitForWithinShort(line.where, code, threshold)
  if (ms > MAX_MS) throw waitForWithinLong(line.where, code)
  return code
}

/** Resolves a waitFor line: the event, where it comes from and how long the run waits for it. */
export function resolveWaitFor(request: Request, event: Event): Resolved {
  const { line } = request
  const { key, title } = line.where
  const payload =
    event.payload === undefined
      ? undefined
      : convertSchema(event.payload, { cls: line.where.cls, property: 'payload' }, 'input')
  const step = compact({
    id: key,
    kind: 'waitFor',
    title: line.node.title === undefined ? `Wait for ${lowerFirst(title)}` : title,
    optional: line.node.optional,
    after: line.node.after?.code,
    event: kebabCase(line.where.cls),
    source: event.source,
    payload,
    within: withinOf(request),
    otherwise: line.node.otherwise,
  })
  return { step, keys: [[key, payload]] }
}
