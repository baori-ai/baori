import { missingCondition, misplacedModifier } from '../errors/flow.js'
import type { ResearchCaps } from './research.js'

/** The kinds of line a flow records. */
export type NodeKind =
  | 'step'
  | 'parallel'
  | 'each'
  | 'reduce'
  | 'research'
  | 'gate'
  | 'approval'
  | 'notify'
  | 'wait'
  | 'memory'
  | 'knowledge'

/** What a memory or knowledge line does. */
type Verb = 'recall' | 'remember' | 'forget' | 'search'

/** A mapping, condition, show or message: recorded, never run in the flow builder. */
export type Fn = (c: never) => unknown

/** A class a line names. */
export type Target = new () => object

/** A duration as agent.yaml writes it (2d) and as a sentence says it (2 days). */
export interface Duration {
  readonly code: string
  readonly words: string
}

/** What happens when a line does not resolve. */
export interface Otherwise {
  readonly action: 'stop' | 'continue' | 'handover' | 'alert'
  readonly to?: string
  readonly via?: Readonly<Record<string, string>>
  readonly reason?: string
}

/** A condition and the label given first, if any. */
export interface Condition {
  readonly fn: Fn
  readonly label: string | undefined
}

/** A pause: a duration or a moment. */
interface Pause {
  readonly for?: Duration
  readonly until?: string
}

/** One line of a flow, as data. */
export interface FlowNode {
  readonly kind: NodeKind
  readonly line: number
  readonly target?: Target
  readonly id?: string
  readonly renamed?: boolean
  readonly title?: string
  readonly map?: Fn
  readonly condition?: Condition
  readonly optional?: boolean
  readonly tries?: number
  readonly fallback?: Target
  readonly otherwise?: Otherwise
  readonly within?: Duration
  readonly after?: Duration
  readonly remindAfter?: Duration
  readonly escalateAfter?: Duration
  readonly pause?: Pause
  readonly entries?: readonly FlowNode[]
  readonly verb?: Verb
  readonly about?: Fn
  readonly increment?: readonly string[]
  readonly appendTo?: readonly string[]
  readonly question?: Fn
  /** A loop's list: a mapping that names a list in the context. */
  readonly list?: Fn
  /** A loop's list read from a connector read tool page by page, instead of a mapping. */
  readonly source?: new () => object
  /** A reduce's carried value before the first item. */
  readonly start?: unknown
  /** The item field that keys an each loop's items (.keyedBy). */
  readonly itemKey?: string
  /** A research line's caps: its most rounds, its most branches and each branch's deadline. */
  readonly research?: ResearchCaps
}

/** What a modifier changes on its line. */
export type Patch = Partial<Omit<FlowNode, 'kind' | 'line'>>

/** The recorded flow: its lines, its output mapping and what happens when it fails. */
export interface FlowRecord {
  readonly nodes: readonly FlowNode[]
  readonly output: Fn | undefined
  readonly onFailed: Otherwise | undefined
}

const anyLine: readonly NodeKind[] = [
  'step',
  'parallel',
  'each',
  'reduce',
  'research',
  'gate',
  'approval',
  'notify',
  'wait',
  'memory',
  'knowledge',
]
const ending: readonly NodeKind[] = ['step', 'gate', 'approval']
const stores: readonly NodeKind[] = ['memory', 'knowledge']

/** A modifier of the flow vocabulary. */
export type Modifier =
  | 'title'
  | 'as'
  | 'with'
  | 'when'
  | 'optional'
  | 'tries'
  | 'orUse'
  | 'orContinue'
  | 'about'
  | 'increment'
  | 'append'
  | 'for'
  | 'orStop'
  | 'orHandOver'
  | 'within'
  | 'after'
  | 'remindAfter'
  | 'escalateAfter'
  | 'keyedBy'

const applies: Readonly<Record<Modifier, readonly NodeKind[]>> = {
  title: anyLine,
  as: anyLine,
  with: ['step', 'memory'],
  when: ['step', 'approval', 'notify', ...stores],
  optional: ['step', ...stores],
  tries: ['step'],
  orUse: ['step'],
  orContinue: ['step', ...stores],
  about: stores,
  increment: ['memory'],
  append: ['memory'],
  for: ['knowledge'],
  orStop: ending,
  orHandOver: ending,
  within: ['approval', 'step'],
  after: ['step', 'approval', 'notify'],
  remindAfter: ['approval'],
  escalateAfter: ['approval'],
  keyedBy: ['each'],
}

/** The line with the modifier applied, or the sentence that says where it belongs. */
export function amended(node: FlowNode | undefined, modifier: Modifier, patch: Patch): FlowNode {
  const allowed: readonly NodeKind[] = applies[modifier]
  if (node === undefined) throw misplacedModifier({ modifier, line: 1, kind: 'empty', allowed })
  if (!allowed.includes(node.kind)) {
    throw misplacedModifier({ modifier, line: node.line, kind: node.kind, allowed })
  }
  return {
    ...node,
    ...patch,
    ...grown(node, patch, 'increment'),
    ...grown(node, patch, 'appendTo'),
  }
}

function grown(node: FlowNode, patch: Patch, name: 'increment' | 'appendTo'): Patch {
  const added = patch[name]
  return added === undefined ? {} : { [name]: [...(node[name] ?? []), ...added] }
}

/** A condition from the label-first or the plain form. */
export function toCondition(first: string | Fn, second: Fn | undefined): Condition {
  if (typeof first !== 'string') return { fn: first, label: undefined }
  if (second === undefined) throw missingCondition(first)
  return { fn: second, label: first }
}
