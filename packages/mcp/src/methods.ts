/**
 * The methods the server answers: initialize on the one pinned revision, ping, tools/list paged and tools/call.
 * initialize follows MCP's lifecycle rule: whatever revision the client asks for, or none, the server answers with its
 * own PROTOCOL_VERSION and the client decides whether to go on. It never switches to the requested revision.
 */
import { RULES } from '@baori/contract/mcp-standard'

import { PROTOCOL_VERSION } from './index.ts'
import { errorCodes, RpcError, type Method } from './jsonrpc.ts'
import { callTool, listingOf, toolsFor, type ToolDeps } from './tools.ts'
import { pageOf } from './tools/paging.ts'

const serverInfo = { name: 'baori-mcp', version: '0.1.0' } as const

/** How many tools one tools/list page holds. */
const toolsPageSize = 50

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const invalid = (message: string, code: string): RpcError =>
  new RpcError(errorCodes.invalidParams, message, { code, next_step: RULES.errors[code] ?? '' })

const textIn = (value: unknown, key: string): string | undefined =>
  isObject(value) && typeof value[key] === 'string' ? value[key] : undefined

function initialized(): unknown {
  return {
    protocolVersion: PROTOCOL_VERSION,
    capabilities: { tools: {} },
    serverInfo,
    instructions:
      'Reads this Baori project, proposes releases and roll backs for a person to sign, and runs the local Baori commands. No tool signs.',
  }
}

async function listed(deps: ToolDeps, params: unknown, pageSize: number): Promise<unknown> {
  const cursor = isObject(params) && typeof params.cursor === 'string' ? params.cursor : undefined
  const page = pageOf(await toolsFor(deps), { list: 'tools/list', cursor }, pageSize)
  if (page === undefined) throw invalid('That cursor is not from tools/list.', 'cursor_invalid')
  return {
    tools: page.items.map(listingOf),
    ...(page.next_cursor === undefined ? {} : { nextCursor: page.next_cursor }),
  }
}

/**
 * The methods the server answers. The host writes `_meta` beside the arguments of a call, and the arguments are all
 * that the AI writes, so the session id is read from `_meta` alone.
 */
export function methodsOf(
  deps: ToolDeps,
  pageSize: number = toolsPageSize,
): ReadonlyMap<string, Method> {
  let client: string | undefined
  return new Map<string, Method>([
    [
      'initialize',
      (params) => {
        client = isObject(params) ? textIn(params.clientInfo, 'name') : undefined
        return initialized()
      },
    ],
    ['ping', () => ({})],
    ['tools/list', (params) => listed(deps, params, pageSize)],
    [
      'tools/call',
      (params) => {
        if (!isObject(params) || typeof params.name !== 'string')
          throw invalid('tools/call needs a tool name.', 'input_invalid')
        const caller = { client, sessionId: textIn(params._meta, 'sessionId') }
        return callTool({ ...deps, caller }, params.name, params.arguments)
      },
    ],
  ])
}
