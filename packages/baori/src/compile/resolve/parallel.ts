import { compact } from '../scope.js'
import type { KeyEntry, Request, Resolved } from './request.js'
import { resolveStep } from './step.js'

/** Resolves a parallel group: every entry sees the context before the group. */
export function resolveParallel(request: Request): Resolved {
  const { line } = request
  const entries = line.entries.map((entry) => resolveStep({ ...request, line: entry }))
  const keys: KeyEntry[] = [[line.where.key, undefined], ...entries.flatMap((entry) => entry.keys)]
  const step = compact({
    id: line.where.key,
    kind: 'parallel',
    title: line.where.title,
    steps: entries.map((entry) => entry.step),
  })
  return { step, keys }
}
