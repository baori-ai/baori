import { listed } from '../../errors/where.js'
import { lowerFirst } from '../../names.js'
import { compact } from '../scope.js'
import type { Line } from '../unit.js'
import type { KeyEntry, Request, Resolved } from './request.js'
import { resolveStep } from './step.js'

/** How many leading words all entries share, with each entry keeping at least one. */
function sharedWords(titles: readonly (readonly string[])[]): number {
  const [first = []] = titles
  const shortest = Math.min(...titles.map((words) => words.length))
  const differs = first.findIndex((word, at) => titles.some((words) => words[at] !== word))
  return Math.min(differs < 0 ? first.length : differs, shortest - 1)
}

/** A group's plan title: .title, else its entries' titles, their shared opening said once. */
function titleOf(line: Line): string {
  const titles = line.entries.map((entry) => entry.where.title)
  if (line.node.title !== undefined || titles.length === 0) return line.where.title
  const words = titles.map((title) => title.split(' '))
  const shared = sharedWords(words)
  const rests = words.map((entry) => entry.slice(shared).join(' '))
  const named = rests.map((rest, at) => (at === 0 ? rest : lowerFirst(rest)))
  return [...(words[0] ?? []).slice(0, shared), listed(named)].join(' ')
}

/** Resolves a parallel group: every entry sees the context before the group. */
export function resolveParallel(request: Request): Resolved {
  const { line } = request
  const entries = line.entries.map((entry) => {
    const others = line.entries.filter((other) => other !== entry)
    const siblings = new Map(others.map((other) => [other.where.key, line.where.key]))
    return resolveStep({ ...request, line: entry, scope: { ...request.scope, siblings } })
  })
  const keys: KeyEntry[] = [[line.where.key, undefined], ...entries.flatMap((entry) => entry.keys)]
  const step = compact({
    id: line.where.key,
    kind: 'parallel',
    title: titleOf(line),
    steps: entries.map((entry) => entry.step),
  })
  return { step, keys }
}
