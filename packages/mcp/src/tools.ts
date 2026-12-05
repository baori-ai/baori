/**
 * The tool list and the call of one tool under the MCP tool standard. A result carries its data twice: as
 * structuredContent matching the tool's outputSchema, and as one block of JSON text for older hosts. A tool error is
 * a result with isError and { code, message, next_step }. An old tool name answers tool_renamed naming the new tool.
 * Nothing here takes, shows or returns a key, a sign-in code or a fingerprint.
 */
import { problemOf, TOOL_NAMES, TOOL_RENAMES } from '@baori/contract/mcp-standard'
import { setAsideReader } from 'baori/api'

import { errorCodes, RpcError } from './jsonrpc.ts'
import { failed, type Outcome, type Tool, type ToolDeps } from './tools/define.ts'
import { commandTools } from './tools/i10-commands.ts'
import { dataTools } from './tools/i10-data.ts'
import { projectTools } from './tools/project.ts'

export type { ToolDeps } from './tools/define.ts'

/** Every tool, in the order tools/list gives them. */
const every: readonly Tool[] = [...projectTools, ...dataTools, ...commandTools]

/** Every tool, in the order of TOOL_NAMES (tool-names.json). */
export const tools: readonly Tool[] = TOOL_NAMES.flatMap((name) =>
  every.filter((tool) => tool.name === name),
)

/** The tools this project lists: none while Baori is set aside, so Paqad's own tools stand alone (AF-D144, AF-D145). */
export async function toolsFor(deps: Pick<ToolDeps, 'projectRoot'>): Promise<readonly Tool[]> {
  return (await setAsideReader().isSetAside(deps.projectRoot)) ? [] : tools
}

/** A tool as tools/list shows it: everything but its run. */
export type ToolListing = Omit<Tool, 'run'>

export const listingOf = (tool: Tool): ToolListing => ({
  name: tool.name,
  title: tool.title,
  description: tool.description,
  inputSchema: tool.inputSchema,
  outputSchema: tool.outputSchema,
  annotations: tool.annotations,
})

/** The MCP result of a call. */
export interface ToolResult {
  readonly content: readonly { readonly type: 'text'; readonly text: string }[]
  readonly structuredContent: Readonly<Record<string, unknown>>
  readonly isError?: true
}

/** The names a failure may speak in its own words: the sentences of Baori's own refusals. */
const speaking = new Set(['BuildError', 'RoadError', 'SignerRefusal'])

/** A failure as a plain sentence. Anything not from Baori's own refusals is not repeated. */
function sentenceOf(error: unknown): string {
  if (error instanceof Error && speaking.has(error.name) && error.message !== '')
    return error.message
  return 'Something went wrong inside the Baori MCP server. Nothing was changed.'
}

const resultOf = (outcome: Outcome): ToolResult => {
  const body: Readonly<Record<string, unknown>> = outcome.ok ? outcome.data : { ...outcome.error }
  return {
    content: [{ type: 'text', text: JSON.stringify(body) }],
    structuredContent: body,
    ...(outcome.ok ? {} : { isError: true as const }),
  }
}

function renamed(name: string): Outcome | undefined {
  const to = TOOL_RENAMES[name]
  if (to === undefined) return undefined
  return failed('tool_renamed', `${name} is now ${to}.`, `Call ${to} instead.`)
}

async function ran(deps: ToolDeps, tool: Tool, given: unknown): Promise<Outcome> {
  const args = given ?? {}
  const problem = problemOf(tool.inputSchema, args)
  if (problem !== undefined) return failed('input_invalid', `${tool.name}: ${problem}.`)
  try {
    return await tool.run(deps, args as Readonly<Record<string, unknown>>)
  } catch (error) {
    deps.log(`${tool.name} failed: ${error instanceof Error ? error.name : 'unknown error'}`)
    return failed(
      'internal_error',
      sentenceOf(error),
      'Read the Baori MCP lines on stderr, then try once more.',
    )
  }
}

/** Runs one tool. An old name answers tool_renamed; a name that never was a tool is a protocol error. */
export async function callTool(deps: ToolDeps, name: string, given: unknown): Promise<ToolResult> {
  const tool = (await toolsFor(deps)).find((one) => one.name === name)
  if (tool !== undefined) return resultOf(await ran(deps, tool, given))
  const old = renamed(name)
  if (old !== undefined) return resultOf(old)
  throw new RpcError(errorCodes.invalidParams, `There is no tool named ${name}.`, {
    code: 'not_found',
    next_step: 'Call tools/list and pick a tool it names.',
  })
}
