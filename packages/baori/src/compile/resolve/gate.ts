import { compact } from '../scope.js'
import { conditionOf, type Request, type Resolved } from './request.js'

/** Resolves a stopUnless line: its id and label come from what it reads. */
export function resolveGate(request: Request): Resolved {
  const { line } = request
  const step = compact({
    id: line.where.key,
    kind: 'gate',
    title: line.where.title,
    condition: conditionOf(request, 'unless'),
    otherwise: line.node.otherwise ?? { action: 'stop' },
  })
  return { step, keys: [[line.where.key, undefined]] }
}
