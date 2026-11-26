/**
 * The local Baori MCP server: JSON-RPC 2.0 over stdio, initialize, tools/list and tools/call, nothing else. stdout
 * carries protocol frames only; every log line goes to stderr. Local only: it is not the guard's MCP and shares no
 * code with it.
 */
import { existsSync, realpathSync } from 'node:fs'
import { join, sep } from 'node:path'
import type { Readable } from 'node:stream'

import * as api from 'baori/api'

import { PROTOCOL_VERSION } from './index.js'
import {
  answerLine,
  errorCodes,
  errorFrame,
  LineSplitter,
  RpcError,
  type Method,
} from './jsonrpc.js'
import { toolDefinitions } from './schemas.js'
import { callTool, type ToolDeps } from './tools.js'

const serverInfo = { name: 'baori-mcp', version: '0.1.0' } as const

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === 'object' && value !== null && !Array.isArray(value)

const invalid = (message: string): RpcError => new RpcError(errorCodes.invalidParams, message)

/** The methods the server answers. */
export function methodsOf(deps: ToolDeps): ReadonlyMap<string, Method> {
  return new Map<string, Method>([
    [
      'initialize',
      (params) => {
        if (!isObject(params) || typeof params.protocolVersion !== 'string')
          throw invalid('initialize needs a protocolVersion.')
        return {
          protocolVersion: PROTOCOL_VERSION,
          capabilities: { tools: {} },
          serverInfo,
          instructions:
            'Releases this project to its connected Baori server, goes back, and helps fix a failed staging release.',
        }
      },
    ],
    ['ping', () => ({})],
    ['tools/list', () => ({ tools: toolDefinitions })],
    [
      'tools/call',
      (params) => {
        if (!isObject(params) || typeof params.name !== 'string')
          throw invalid('tools/call needs a tool name.')
        return callTool(deps, params.name, params.arguments)
      },
    ],
  ])
}

/** What the server reads, writes and runs with. */
export interface ServeOptions {
  readonly input: Readable
  /** Writes one protocol frame (a line). */
  readonly write: (frame: string) => void
  readonly deps: ToolDeps
}

/** Serves one session: answers each input line in order, and resolves when the input ends. */
export function serve(options: ServeOptions): Promise<void> {
  const methods = methodsOf(options.deps)
  let chain: Promise<void> = Promise.resolve()
  const queue = (work: () => Promise<void>): void => {
    chain = chain.then(work)
  }
  const splitter = new LineSplitter(
    (line) => {
      queue(async () => {
        const reply = await answerLine(line, methods)
        if (reply !== undefined) options.write(reply)
      })
    },
    () => {
      queue(() => {
        options.write(errorFrame(null, errorCodes.invalidRequest, 'That line is over 1 MiB.'))
        return Promise.resolve()
      })
    },
  )
  options.input.setEncoding('utf8')
  return new Promise((resolve) => {
    options.input.on('data', (chunk: string) => {
      splitter.push(chunk)
    })
    options.input.on('end', () => {
      splitter.end()
      void chain.then(resolve)
    })
  })
}

/**
 * True when the server file sits inside a project's node_modules (a folder with a package.json beside it). Run that
 * way, the project's own code could stand in for the server. A global install has no such project and is fine.
 */
export function insideProjectModules(
  file: string,
  exists: (path: string) => boolean = existsSync,
): boolean {
  const parts = file.split(sep)
  for (let at = 1; at < parts.length; at += 1) {
    if (
      parts[at] === 'node_modules' &&
      exists(join(parts.slice(0, at).join(sep) || sep, 'package.json'))
    )
      return true
  }
  return false
}

/** Where the server starts from, and the streams and checks it runs with; the bin gives the real ones. */
export interface StartOptions {
  readonly file: string
  readonly projectRoot: string
  readonly stdin: Readable
  readonly stdout: (text: string) => void
  readonly stderr: (text: string) => void
  /** The real path of a file, with links followed. */
  readonly realPath?: (file: string) => string
  readonly exists?: (path: string) => boolean
  /** The CLI's functions and seams; the real ones unless a test gives its own. */
  readonly deps?: Pick<ToolDeps, 'api' | 'seams'>
}

/** The real baori/api, with the guard build it offers, so a release through the MCP runs the same gate as the CLI. */
export function realParts(): Pick<ToolDeps, 'api' | 'seams'> {
  return { api, seams: { buildGuard: api.buildGuard } }
}

/** Starts the server. Refuses to start from inside a project's node_modules. Gives the exit code. */
export async function start(options: StartOptions): Promise<number> {
  const real = (options.realPath ?? realpathSync)(options.file)
  if (
    insideProjectModules(real, options.exists) ||
    insideProjectModules(options.file, options.exists)
  ) {
    options.stderr(
      'Baori MCP will not start from inside a project node_modules folder. Install it globally and run baori-mcp.\n',
    )
    return 1
  }
  await serve({
    input: options.stdin,
    write: (frame) => {
      options.stdout(`${frame}\n`)
    },
    deps: {
      projectRoot: options.projectRoot,
      log: (line) => {
        options.stderr(`${line}\n`)
      },
      ...(options.deps ?? realParts()),
    },
  })
  return 0
}
