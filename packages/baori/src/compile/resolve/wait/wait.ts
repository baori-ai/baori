import { compact } from '../../scope.js'
import type { Request, Resolved } from '../request.js'

/** Resolves a wait line: a duration or a moment. */
export function resolveWait(request: Request): Resolved {
  const { line } = request
  const step = compact({
    id: line.where.key,
    kind: 'wait',
    title: line.where.title,
    for: line.node.pause?.for?.code,
    until: line.node.pause?.until,
  })
  return { step, keys: [[line.where.key, undefined]] }
}
