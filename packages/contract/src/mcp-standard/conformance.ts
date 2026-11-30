/**
 * The conformance check of the MCP tool standard, driven by rules.json. It reads a snapshot a repository records
 * from its own server (the tools/list answer, recorded results, paging and the initialize answers) and gives every
 * problem by rule id. Baori, Egret and Paqad run the same check on their own snapshots.
 */
import { resultProblems, serverProblems } from './conformance-results.js'
import type { Shape } from './shape.js'
import { checkOf, RULES } from './standard.js'

/** A tool as tools/list gave it. */
export interface ListedTool {
  readonly name: string
  readonly title?: string
  readonly description?: string
  readonly inputSchema?: Shape
  readonly outputSchema?: Shape
  readonly annotations?: Readonly<Record<string, unknown>>
}

/** A recorded tools/call result. */
export interface Recorded {
  readonly tool: string
  readonly structuredContent?: Readonly<Record<string, unknown>>
  readonly isError?: boolean
}

/** What a repository records from its server for the check. */
export interface Snapshot {
  /** The protocolVersion initialize answered with. */
  readonly revision: string
  /**
   * What initialize gave when another revision was asked for: the revision asked for, the protocolVersion it
   * answered with, and the error code when it refused.
   */
  readonly otherRevision?: {
    readonly requested?: unknown
    readonly answered?: unknown
    readonly code?: unknown
  }
  /** Every tool, all tools/list pages followed. */
  readonly tools: readonly ListedTool[]
  /** True when a short tools/list page gave a cursor and that cursor gave the rest. */
  readonly toolsPaged: boolean
  readonly results: readonly Recorded[]
  /** The error code a made-up cursor drew, per paged tool and for tools/list. */
  readonly badCursor: Readonly<Record<string, unknown>>
}

/** One way a snapshot breaks the standard. */
export interface Problem {
  readonly rule: string
  readonly tool?: string
  readonly message: string
}

const hintKeys = (checkOf('four-hints').hints ?? []) as readonly string[]
const actionOf = (name: string): string => name.slice(name.lastIndexOf('_') + 1)

function nameProblems(tool: ListedTool): Problem[] {
  const check = checkOf('name-shape')
  const prefixes = (check.forbidden_prefixes ?? []) as readonly string[]
  const shaped = new RegExp(String(check.pattern), 'u').test(tool.name)
  const prefixed = prefixes.some((prefix) => tool.name.startsWith(prefix))
  if (shaped && !prefixed) return []
  return [
    {
      rule: 'name-shape',
      tool: tool.name,
      message: 'name is not thing_action without a product prefix',
    },
  ]
}

function actionProblems(tool: ListedTool): Problem[] {
  const word = RULES.actions[actionOf(tool.name)]
  if (word === undefined)
    return [{ rule: 'one-action', tool: tool.name, message: 'name does not end in an action word' }]
  const hints = tool.annotations ?? {}
  const fixed: Readonly<Record<string, unknown>> = { ...word }
  return hintKeys
    .filter((key) => typeof fixed[key] === 'boolean' && hints[key] !== fixed[key])
    .map((key) => ({
      rule: 'one-action',
      tool: tool.name,
      message: `${key} does not agree with the action word`,
    }))
}

function describedProblems(tool: ListedTool): Problem[] {
  const missing = [
    (tool.title ?? '').trim() === '' ? 'title' : undefined,
    (tool.description ?? '').trim() === '' ? 'description' : undefined,
    tool.inputSchema === undefined ? 'inputSchema' : undefined,
    tool.outputSchema === undefined ? 'outputSchema' : undefined,
    tool.inputSchema?.additionalProperties === false
      ? undefined
      : 'inputSchema additionalProperties false',
  ].filter((part) => part !== undefined)
  return missing.map((part) => ({
    rule: 'described-shape',
    tool: tool.name,
    message: `${part} is missing`,
  }))
}

function hintProblems(tool: ListedTool): Problem[] {
  const hints = tool.annotations ?? {}
  const absent = hintKeys.filter((key) => typeof hints[key] !== 'boolean')
  const problems = absent.map((key) => ({
    rule: 'four-hints',
    tool: tool.name,
    message: `${key} is absent`,
  }))
  const destructive = (checkOf('four-hints').destructive_tools ?? []) as readonly string[]
  if (
    destructive.includes(tool.name) &&
    (hints.destructiveHint !== true || hints.readOnlyHint !== false)
  )
    problems.push({
      rule: 'four-hints',
      tool: tool.name,
      message: 'a release proposal must be destructive and not read only',
    })
  return problems
}

function pagedProblems(tool: ListedTool, snapshot: Snapshot): Problem[] {
  const check = checkOf('paged-lists')
  if (!((check.paged_actions ?? []) as readonly string[]).includes(actionOf(tool.name))) return []
  const paged =
    tool.inputSchema?.properties?.[String(check.cursor_key)] !== undefined &&
    tool.outputSchema?.properties?.[String(check.next_key)] !== undefined &&
    snapshot.badCursor[tool.name] === check.bad_cursor_error
  return paged
    ? []
    : [{ rule: 'paged-lists', tool: tool.name, message: 'the list is not cursor paged' }]
}

/** Every problem the snapshot has under rules.json; none means the server conforms. */
export function conformanceProblems(snapshot: Snapshot): Problem[] {
  const byName = new Map(snapshot.tools.map((tool) => [tool.name, tool]))
  return [
    ...serverProblems(snapshot),
    ...snapshot.tools.flatMap((tool) => [
      ...nameProblems(tool),
      ...actionProblems(tool),
      ...describedProblems(tool),
      ...hintProblems(tool),
      ...pagedProblems(tool, snapshot),
    ]),
    ...snapshot.results.flatMap((recorded) => resultProblems(recorded, byName.get(recorded.tool))),
  ]
}
