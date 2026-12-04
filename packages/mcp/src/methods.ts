/**
 * The methods the server answers: initialize on the one pinned revision, ping, tools/list paged and tools/call.
 * initialize follows MCP's lifecycle rule: whatever revision the client asks for, or none, the server answers with its
 * own PROTOCOL_VERSION and the client decides whether to go on. It never switches to the requested revision.
 */
import { RULES } from '@baori/contract/mcp-standard'

import { PROTOCOL_VERSION } from './index.js'
import { errorCodes, RpcError, type Method } from './jsonrpc.js'
import { callTool, listingOf, toolsFor, type ToolDeps } from './tools.js'
import { pageOf } from './tools/paging.js'

const serverInfo = { name: 'baori-mcp', version: '0.1.0' } as const

/** How many tools one tools/list page holds. */
const toolsPageSize = 50

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const invalid = (message: string, code: string): RpcError =>
  new RpcError(errorCodes.invalidParams, message, { code, next_step: RULES.errors[code] ?? '' })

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

/** The methods the server answers. */
export function methodsOf(
  deps: ToolDeps,
  pageSize: number = toolsPageSize,
): ReadonlyMap<string, Method> {
  return new Map<string, Method>([
    ['initialize', initialized],
    ['ping', () => ({})],
    ['tools/list', (params) => listed(deps, params, pageSize)],
    [
      'tools/call',
      (params) => {
        if (!isObject(params) || typeof params.name !== 'string')
          throw invalid('tools/call needs a tool name.', 'input_invalid')
        return callTool(deps, params.name, params.arguments)
      },
    ],
  ])
}
