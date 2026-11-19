import { loopKeyClash, loopListNotList, researchBadCaps } from '../../../errors/loops/loops.js'
import { checkReads } from '../../reads.js'
import { compact, schemaAt, withKey, type JsonSchema, type Scope } from '../../scope.js'
import { slotOf } from '../../unit.js'
import type { Request, Resolved } from '../request.js'
import { resolveStep } from '../step.js'

/** The names a research step's own steps read: the question, the round, the last join, a branch's small question, and the join's answers and gaps. */
const researchNames: readonly string[] = [
  'question',
  'round',
  'previous',
  'item',
  'answers',
  'gaps',
]

const plainPath = /^\(?\s*(\w+)\s*\)?\s*=>\s*\1((\??\.\w+)+)$/
const within = /^[1-9]\d*(s|m|h)$/

const text: JsonSchema = { type: 'string' }
const gaps: JsonSchema = {
  type: 'array',
  items: { type: 'object', properties: { question: text, reason: text } },
}

/** The context path the question mapping names, refused when it is not one path. */
function questionOf(request: Request): string {
  const { unit, line, scope } = request
  const { reads, source } = slotOf(unit, line, 'list')
  const [path] = reads
  if (reads.length !== 1 || path === undefined || !plainPath.test(source.trim())) {
    throw loopListNotList(
      line.where,
      'research',
      'its question mapping does not name one value in the context',
    )
  }
  checkReads(line.where, reads, scope)
  return path
}

/** The caps, refused when a count is not a whole number of at least one or the deadline is not like 30s, 5m or 1h. */
function capsOf(request: Request): { rounds: number; branches: number; branchWithin: string } {
  const caps = request.line.node.research
  const count = (n: unknown): boolean => Number.isInteger(n) && (n as number) >= 1
  if (
    caps === undefined ||
    !count(caps.rounds) ||
    !count(caps.branches) ||
    !within.test(caps.branchWithin)
  ) {
    throw researchBadCaps(request.line.where)
  }
  return caps
}

/** Resolves a research line: its question, its caps and its split, branch and join, each seeing what it is given. */
export function resolveResearch(request: Request): Resolved {
  const { line, scope } = request
  const { where } = line
  if (researchNames.includes(where.key))
    throw loopKeyClash(where, `which a research step keeps for its own steps`)
  const path = questionOf(request)
  const caps = capsOf(request)
  const asked = withKey(scope, 'question', schemaAt(scope, path))
  const round = withKey(asked, 'round', { type: 'number' })
  const scopes: Scope[] = [
    withKey(round, 'previous', undefined),
    withKey(scope, 'item', text),
    withKey(withKey(round, 'answers', { type: 'array' }), 'gaps', gaps),
  ]
  const steps = line.entries.map((entry, index) => {
    if (researchNames.includes(entry.where.key)) {
      throw loopKeyClash(
        entry.where,
        `which the research step ${where.key} keeps for its own steps`,
      )
    }
    return resolveStep({ ...request, line: entry, scope: scopes[index] ?? scope }).step
  })
  const step = compact({
    id: where.key,
    kind: 'research',
    title: where.title,
    reads: [path],
    ...caps,
    steps,
  })
  const output: JsonSchema = {
    type: 'object',
    properties: { answer: {}, gaps, rounds: { type: 'number' } },
  }
  return { step, keys: [[where.key, output]] }
}
