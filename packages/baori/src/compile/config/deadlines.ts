import { badDeadline } from '../../errors/config/project.js'
import type { BaoriConfig } from '../../project/define-config.js'

/** The timing an approval that declares none takes. */
interface ApprovalDeadlines {
  readonly within: string
  readonly remindAfter: string
  readonly remindAgainAfter: string
  readonly escalateAfter: string
}

/** The deadline of each kind of parked step, after the project's values are merged over the defaults. */
export interface Deadlines {
  readonly modelCallback: string
  readonly modelBatch: string
  readonly slowTool: string
  readonly webhook: string
  readonly approval: ApprovalDeadlines
}

/** The B4 table: what each kind of wait gets when baori.config.ts says nothing. */
export const defaultDeadlines: Deadlines = {
  modelCallback: '30m',
  modelBatch: '24h',
  slowTool: '1h',
  webhook: '24h',
  approval: { within: '7d', remindAfter: '1d', remindAgainAfter: '3d', escalateAfter: '5d' },
}

/** A duration code as plan.json states it. */
const DURATION = /^\d+(ms|s|m|h|d|w)$/u

type Block = Readonly<Record<string, unknown>>

function blockOf(value: unknown, path: string): Block {
  if (value === undefined) return {}
  if (typeof value === 'object' && value !== null && !Array.isArray(value)) return value as Block
  throw badDeadline(path, value)
}

function merged<T extends object>(defaults: T, given: Block, prefix: string): T {
  const entries = Object.entries(defaults).map(([key, fallback]: [string, unknown]) => {
    const value = given[key]
    if (typeof fallback !== 'string' || value === undefined) return [key, fallback] as const
    if (typeof value === 'string' && DURATION.test(value)) return [key, value] as const
    throw badDeadline(`${prefix}.${key}`, value)
  })
  return Object.fromEntries(entries) as T
}

/** The project's deadlines merged key by key over the defaults; a value that is no duration is refused. */
export function deadlinesOf(config: BaoriConfig | undefined): Deadlines {
  const given = blockOf(config?.deadlines, 'deadlines')
  const top = merged(defaultDeadlines, given, 'deadlines')
  const approval = merged(
    defaultDeadlines.approval,
    blockOf(given.approval, 'deadlines.approval'),
    'deadlines.approval',
  )
  return { ...top, approval }
}
