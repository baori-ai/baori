import { spawn } from 'node:child_process'

import { mcpFailed, mcpGuardFailed } from '../../errors/connectors/mcp.js'
import type { Listing } from './pin-file.js'

/** How the framework reaches an MCP server: the guard's binary, the compiled connections and the keys. */
export interface McpGuard {
  readonly binary: string
  /** The compiled connections file the guard reads the address and the hosts from. */
  readonly connections: string
  /** The values of the env keys, placed in the guard child's environment and nowhere else. */
  readonly keys: Readonly<Record<string, string>>
}

/** The answer of one tool call as the server gave it. Its text is the server's own and untrusted. */
export interface McpResult {
  readonly structuredContent?: unknown
  readonly content?: unknown
  readonly isError?: boolean
}

interface Answer {
  readonly ok: boolean
  readonly kind?: string
  readonly message?: string
  readonly listing?: Listing
  readonly result?: McpResult
}

interface Ended {
  readonly code: number | null
  readonly out: string
  readonly err: string
}

function run(guard: McpGuard, args: readonly string[], input: string): Promise<Ended> {
  return new Promise((resolve) => {
    const child = spawn(
      guard.binary,
      ['mcp', args[0] ?? '', '--connections', guard.connections, ...args.slice(1)],
      {
        env: { ...guard.keys },
        stdio: ['pipe', 'pipe', 'pipe'],
      },
    )
    const said = { out: '', err: '' }
    child.stdout.setEncoding('utf8').on('data', (chunk: string) => (said.out += chunk))
    child.stderr.setEncoding('utf8').on('data', (chunk: string) => (said.err += chunk))
    child.stdin.on('error', () => undefined)
    child.once('error', () => {
      resolve({ code: null, out: '', err: 'its binary could not start' })
    })
    child.once('close', (code) => {
      resolve({ code, ...said })
    })
    child.stdin.end(input)
  })
}

function answerOf(connection: string, { code, out, err }: Ended): Answer {
  const said = err.trim().split('\n').at(-1) ?? ''
  if (code !== 0) throw mcpGuardFailed(connection, said || `it ended with ${String(code)}`)
  try {
    const answer = JSON.parse(out) as Answer
    if (typeof answer === 'object' && typeof answer.ok === 'boolean') return answer
  } catch {
    throw mcpGuardFailed(connection, 'its answer is not JSON')
  }
  throw mcpGuardFailed(connection, 'its answer is not JSON')
}

async function ask(guard: McpGuard, args: readonly string[], input = ''): Promise<Answer> {
  const connection = args[1] ?? ''
  const answer = answerOf(connection, await run(guard, args, input))
  if (!answer.ok) throw mcpFailed(connection, answer.kind ?? '', answer.message ?? '')
  return answer
}

/** The whole tool list of a connection's server, fetched by the guard with the key in hand. */
export async function listTools(guard: McpGuard, connection: string): Promise<Listing> {
  const { listing } = await ask(guard, ['list', connection])
  if (listing === undefined) throw mcpGuardFailed(connection, 'its answer holds no tool list')
  return listing
}

/** One call of one tool by the name the server gave it, sent once by the guard. */
export async function callTool(
  guard: McpGuard,
  call: { readonly connection: string; readonly name: string; readonly input: unknown },
): Promise<McpResult> {
  const args = ['call', call.connection, call.name]
  const { result } = await ask(guard, args, JSON.stringify(call.input))
  if (result === undefined) throw mcpGuardFailed(call.connection, 'its answer holds no result')
  return result
}
