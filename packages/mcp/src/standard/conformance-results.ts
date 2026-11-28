/** The conformance checks over recorded results and the server's own answers (initialize, tools/list paging). */
import type { ListedTool, Problem, Recorded, Snapshot } from './conformance.js'
import { problemOf } from './shape.js'
import { checkOf, RULES } from './standard.js'

const actionOf = (name: string): string => name.slice(name.lastIndexOf('_') + 1)

const holdsKey = (value: unknown, keys: readonly string[]): boolean =>
  typeof value === 'object' &&
  value !== null &&
  Object.entries(value).some(([key, inner]) => keys.includes(key) || holdsKey(inner, keys))

function errorProblems(recorded: Recorded): Problem[] {
  const content = recorded.structuredContent ?? {}
  const code = String(content.code)
  const nextStep = content.next_step
  if (RULES.errors[code] !== undefined && typeof nextStep === 'string' && nextStep !== '') return []
  return [
    {
      rule: 'stable-errors',
      tool: recorded.tool,
      message: `error ${code} has no known code and next step`,
    },
  ]
}

function proposalProblems(recorded: Recorded): Problem[] {
  const check = checkOf('propose-only')
  if (!((check.write_actions ?? []) as readonly string[]).includes(actionOf(recorded.tool)))
    return []
  const content = recorded.structuredContent ?? {}
  const problems: Problem[] = []
  if (holdsKey(content, (check.forbidden_result_keys ?? []) as readonly string[]))
    problems.push({
      rule: 'propose-only',
      tool: recorded.tool,
      message: 'a proposal holds a signature',
    })
  if (typeof content.next_step !== 'string')
    problems.push({
      rule: 'propose-only',
      tool: recorded.tool,
      message: 'a proposal has no next step',
    })
  return problems
}

/** The problems of one recorded result: an error without a known code and next step, a shape misfit, a signature. */
export function resultProblems(recorded: Recorded, tool: ListedTool | undefined): Problem[] {
  if (recorded.isError === true) return errorProblems(recorded)
  const content = recorded.structuredContent
  const misfit =
    tool?.outputSchema === undefined || content === undefined
      ? 'no outputSchema or no structuredContent'
      : problemOf(tool.outputSchema, content)
  return [
    ...(misfit === undefined
      ? []
      : [
          { rule: 'described-shape', tool: recorded.tool, message: `structuredContent: ${misfit}` },
        ]),
    ...proposalProblems(recorded),
  ]
}

/** The problems of the server's own answers: the pinned revision and tools/list paging. */
export function serverProblems(snapshot: Snapshot): Problem[] {
  const problems: Problem[] = []
  const revision = checkOf('pinned-revision')
  if (snapshot.revision !== revision.revision)
    problems.push({ rule: 'pinned-revision', message: `initialize answered ${snapshot.revision}` })
  const other = snapshot.otherRevision ?? {}
  if (
    other.code !== revision.other_revision_error ||
    typeof other.next_step !== 'string' ||
    other.next_step === ''
  )
    problems.push({
      rule: 'pinned-revision',
      message: 'another revision was not refused with a next step',
    })
  if (
    !snapshot.toolsPaged ||
    snapshot.badCursor['tools/list'] !== checkOf('paged-lists').bad_cursor_error
  )
    problems.push({ rule: 'paged-lists', message: 'tools/list is not cursor paged' })
  return problems
}
