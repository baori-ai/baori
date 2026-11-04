import { spoken } from '../../names.js'
import { compact } from '../scope.js'
import { conditionOf, wordsOf, type Request, type Resolved } from './request.js'

/** A gate's plan title: .title, else its words and, with a hand-over, who takes it. */
function titleOf(request: Request): string {
  const { node, where } = request.line
  if (node.title !== undefined) return where.title
  const sentence = `Stop unless ${wordsOf(request)}`
  const { action, to = '' } = node.otherwise ?? {}
  return action === 'handover' ? `${sentence}, otherwise hand it to ${spoken(to)}` : sentence
}

/** Resolves a stopUnless line: its id and label come from what it reads. */
export function resolveGate(request: Request): Resolved {
  const { line } = request
  const condition = conditionOf(request, 'unless')
  const step = compact({
    id: line.where.key,
    kind: 'gate',
    title: titleOf(request),
    condition,
    otherwise: line.node.otherwise ?? { action: 'stop' },
  })
  return { step, keys: [[line.where.key, undefined]] }
}
