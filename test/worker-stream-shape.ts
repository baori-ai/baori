import type { StreamEvent } from './worker-harness.js'

/** What the comparer holds a stream to: no data values, no show keys, no via. */
export interface Line {
  readonly type: string
  readonly name: string
  readonly path: string
  readonly kind: string
  readonly status: string
}

/** A difference allowed by name and place, and how many times. */
interface Tolerated {
  readonly side: 'example' | 'real'
  readonly matches: (line: Line, before: readonly Line[]) => boolean
  readonly count: number
  readonly what: string
}

const kept = ['customerNotes', 'policies', 'rememberCustomerNotes', 'secondContact']

const tolerated: readonly Tolerated[] = [
  {
    side: 'example',
    matches: (line) => line.name === 'data.flow',
    count: 1,
    what: 'data.flow on type',
  },
  {
    side: 'real',
    matches: (line) => line.type.startsWith('TOOL_CALL_') && line.path === 'fraud.history',
    count: 4,
    what: 'the tool call events of fraud.history',
  },
  {
    side: 'real',
    matches: (line, before) =>
      line.name === 'notify.sent' &&
      line.path === 'largeRefund' &&
      before.some((one) => one.name === 'notify.sent' && one.path === 'largeRefund'),
    count: 1,
    what: 'the outbox notify.sent of the slack via on largeRefund',
  },
  {
    side: 'real',
    matches: (line, before) =>
      line.name === 'approval.bound' && before.at(-1)?.path === 'largeRefund',
    count: 1,
    what: 'approval.bound on largeRefund',
  },
  {
    side: 'real',
    matches: (line) => kept.includes(line.path) || line.name === 'knowledge.synced',
    count: 12,
    what: 'the memory and knowledge lines the refund flow gained after the example',
  },
]

const text = (value: unknown): string => (typeof value === 'string' ? value : '')

function stepOf(event: StreamEvent): Readonly<Record<string, unknown>> {
  const own = event.step ?? event.value?.step
  return (typeof own === 'object' && own !== null ? own : {}) as Readonly<Record<string, unknown>>
}

function pathOf(event: StreamEvent): string {
  const step = stepOf(event)
  const named = text(event.stepName) || text(step.path)
  return named || text(event.toolCallId).replace(/#\d+$/, '')
}

/** One event as the comparer reads it. */
export function lineOf(event: StreamEvent): Line {
  return {
    type: event.type,
    name: text(event.name),
    path: pathOf(event),
    kind: text(stepOf(event).kind),
    status: text(event.status),
  }
}

const words = (line: Line): string =>
  [line.type, line.name, line.path, line.kind, line.status].filter((part) => part !== '').join(' ')

function leavingTolerated(lines: readonly Line[], side: Tolerated['side']): Line[] {
  let left = [...lines]
  for (const rule of tolerated.filter((one) => one.side === side)) {
    const held = left.map((line, index) => rule.matches(line, left.slice(0, index)))
    const found = held.filter(Boolean).length
    if (found !== rule.count) {
      throw new Error(
        `the ${side} stream holds ${String(found)} of ${rule.what}, not ${String(rule.count)}`,
      )
    }
    left = left.filter((_line, index) => held[index] !== true)
  }
  return left
}

const inLookups = (line: Line): boolean => line.path.startsWith('lookups.')

/** Order is free only between the children of lookups: each child keeps its own order. */
function ordered(lines: readonly Line[]): string[] {
  const outside = lines.filter((line) => !inLookups(line))
  const at = outside.findIndex((line) => line.type === 'STEP_STARTED' && line.path === 'lookups')
  const children = lines.filter(inLookups)
  const byChild = [...new Set(children.map((line) => line.path))]
    .sort()
    .flatMap((path) => children.filter((line) => line.path === path))
  return [...outside.slice(0, at + 1), ...byChild, ...outside.slice(at + 1)].map(words)
}

/** Throws naming the first difference between a stream and the example, beyond the ones named above. */
export function expectSameShape(
  example: readonly StreamEvent[],
  real: readonly StreamEvent[],
): void {
  const want = ordered(leavingTolerated(example.map(lineOf), 'example'))
  const got = ordered(leavingTolerated(real.map(lineOf), 'real'))
  for (let index = 0; index < Math.max(want.length, got.length); index += 1) {
    if (want[index] !== got[index]) {
      throw new Error(
        `line ${String(index + 1)} differs: the example has ${String(want[index])}, the stream ${String(got[index])}`,
      )
    }
  }
}
