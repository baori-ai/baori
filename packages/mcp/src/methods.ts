/** The methods the server answers: initialize on the one pinned revision, ping, tools/list paged and tools/call. */
import { PROTOCOL_VERSION } from './index.js'
import { errorCodes, RpcError, type Method } from './jsonrpc.js'
import { RULES } from './standard/standard.js'
import { callTool, listingOf, tools, type ToolDeps } from './tools.js'
import { pageOf } from './tools/paging.js'

const serverInfo = { name: 'baori-mcp', version: '0.1.0' } as const

/** How many tools one tools/list page holds. */
const toolsPageSize = 50

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const invalid = (message: string, code: string): RpcError =>
  new RpcError(errorCodes.invalidParams, message, { code, next_step: RULES.errors[code] ?? '' })

function initialized(params: unknown): unknown {
  if (!isObject(params) || typeof params.protocolVersion !== 'string')
    throw invalid('initialize needs a protocolVersion.', 'input_invalid')
  if (params.protocolVersion !== PROTOCOL_VERSION)
    throw new RpcError(
      errorCodes.invalidParams,
      `This server speaks MCP revision ${PROTOCOL_VERSION} only.`,
      {
        code: 'protocol_revision_unsupported',
        next_step: RULES.errors.protocol_revision_unsupported ?? '',
        supported: [PROTOCOL_VERSION],
        requested: params.protocolVersion,
      },
    )
  return {
    protocolVersion: PROTOCOL_VERSION,
    capabilities: { tools: {} },
    serverInfo,
    instructions:
      'Reads this Baori project, proposes releases and roll backs for a person to sign, and runs the local Baori commands. No tool signs.',
  }
}

function listed(params: unknown, pageSize: number): unknown {
  const cursor = isObject(params) && typeof params.cursor === 'string' ? params.cursor : undefined
  const page = pageOf(tools, { list: 'tools/list', cursor }, pageSize)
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
    ['tools/list', (params) => listed(params, pageSize)],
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
