/**
 * Records the conformance snapshot of Baori's MCP server: the full tools/list over short pages, one recorded result
 * per tool, the errors, a made-up cursor on every paged list and both initialize answers.
 */
import type { ListedTool, Recorded, Snapshot } from '@baori/contract/mcp-standard'

import { PROTOCOL_VERSION } from '../../src/index.ts'
import { RpcError } from '../../src/jsonrpc.ts'
import { methodsOf } from '../../src/server.ts'
import type { ToolDeps, ToolResult } from '../../src/tools.ts'

/** The arguments each tool is called with when its result is recorded. */
export const samples: Readonly<Record<string, Readonly<Record<string, unknown>>>> = {
  project_status: {},
  release_propose: { environment: 'production', image: true },
  release_rollback_propose: { environment: 'production' },
  fix_propose: {},
  fix_try_list: {},
  run_log_list: { environment: 'staging', limit: 2 },
  docs_search: { query: 'release' },
  app_create: { draft: 'missing-draft.json' },
  case_save: { file: 'case.yaml' },
  step_explain: { agent: 'refund' },
  test_run: { made_up: true },
  view_open: {},
  environment_list: {},
  band_state_read: {},
  connector_write: { driver: 'acme' },
  try_cost_estimate: { context_chars: 4000, price_input: 3, price_output: 15 },
  session_receipt_save: {},
}

const madeUpCursor = 'eyJsIjoibm8tc3VjaC1saXN0IiwibyI6MX0'

type Methods = ReturnType<typeof methodsOf>

async function invoke(methods: Methods, name: string, params: unknown): Promise<unknown> {
  try {
    return await methods.get(name)?.(params)
  } catch (error) {
    if (error instanceof RpcError) return { error: { code: error.code, data: error.data } }
    throw error
  }
}

async function allTools(methods: Methods): Promise<{ tools: ListedTool[]; paged: boolean }> {
  const tools: ListedTool[] = []
  let cursor: string | undefined
  let pages = 0
  do {
    const page = (await invoke(methods, 'tools/list', cursor === undefined ? {} : { cursor })) as {
      tools: ListedTool[]
      nextCursor?: string
    }
    tools.push(...page.tools)
    cursor = page.nextCursor
    pages += 1
  } while (cursor !== undefined)
  return { tools, paged: pages > 1 }
}

const recorded = (tool: string, result: ToolResult): Recorded => ({
  tool,
  structuredContent: result.structuredContent,
  ...(result.isError === true ? { isError: true } : {}),
})

async function callOf(methods: Methods, name: string, args: unknown): Promise<ToolResult> {
  return (await invoke(methods, 'tools/call', { name, arguments: args })) as ToolResult
}

async function badCursors(
  methods: Methods,
  tools: readonly ListedTool[],
): Promise<Record<string, unknown>> {
  const codes: Record<string, unknown> = {}
  const listed = (await invoke(methods, 'tools/list', { cursor: madeUpCursor })) as {
    error?: { data?: { code?: unknown } }
  }
  codes['tools/list'] = listed.error?.data?.code
  for (const tool of tools.filter((one) => /_(list|search)$/u.test(one.name))) {
    const args = { ...samples[tool.name], cursor: madeUpCursor }
    codes[tool.name] = (await callOf(methods, tool.name, args)).structuredContent.code
  }
  return codes
}

/** The snapshot of the server built on these deps, with tools/list in pages of five. */
export async function recordSnapshot(deps: ToolDeps): Promise<Snapshot> {
  const methods = methodsOf(deps, 5)
  const hello = (await invoke(methods, 'initialize', { protocolVersion: PROTOCOL_VERSION })) as {
    protocolVersion: string
  }
  const requested = '2024-11-05'
  const other = (await invoke(methods, 'initialize', { protocolVersion: requested })) as {
    protocolVersion?: unknown
    error?: { data?: { code?: unknown } }
  }
  const { tools, paged } = await allTools(methods)
  const results: Recorded[] = []
  for (const tool of tools)
    results.push(recorded(tool.name, await callOf(methods, tool.name, samples[tool.name] ?? {})))
  results.push(recorded('release_propose', await callOf(methods, 'release_propose', { extra: 1 })))
  results.push(recorded('status', await callOf(methods, 'status', {})))
  return {
    revision: hello.protocolVersion,
    otherRevision: {
      requested,
      answered: other.protocolVersion,
      ...(other.error === undefined ? {} : { code: other.error.data?.code ?? 'refused' }),
    },
    tools,
    toolsPaged: paged,
    results,
    badCursor: await badCursors(methods, tools),
  }
}
