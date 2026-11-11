import { mkdtempSync, realpathSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import type { Connections } from '@baori/contract'

import { keyValues } from '../../cli/dev/live.js'
import type { GuardBuild } from '../../cli/guard-process.js'
import type { Environment } from '../../config.js'
import { callTool, listTools, type McpResult } from './guard-mcp.js'
import type { Listing } from './pin-file.js'

/** What reaching a server needs from outside: how the guard's binary is made, and the environment. */
export interface ReachSeams {
  readonly buildGuard: (build: GuardBuild) => Promise<string>
  readonly environment: Environment
}

/** The way to the MCP servers of a project, open for one command and closed after it. */
export interface Reach {
  readonly list: (connection: string) => Promise<Listing>
  readonly call: (connection: string, name: string, input: unknown) => Promise<McpResult>
  readonly close: () => void
}

/** The env keys a connection reads, by name. */
export function keysOf(connections: Connections, connection: string): string[] {
  return (connections.connections[connection]?.env ?? []).map(({ key }) => key)
}

/**
 * Opens the way to the servers: the guard's binary is built once, on the first use, into a scratch
 * folder that also holds the compiled connections it reads. Each run of it gets the keys of its
 * one connection and nothing else, and no key is written anywhere.
 */
export function openReach(root: string, connections: Connections, seams: ReachSeams): Reach {
  const scratch = realpathSync(mkdtempSync(join(tmpdir(), 'baori-mcp-')))
  const file = join(scratch, 'connections.json')
  let binary: Promise<string> | undefined
  const guardFor = async (connection: string) => {
    if (binary === undefined) {
      writeFileSync(file, JSON.stringify(connections))
      binary = seams.buildGuard({ scratch })
    }
    const keys = keyValues(root, keysOf(connections, connection), seams.environment)
    return { binary: await binary, connections: file, keys }
  }
  return {
    list: async (connection) => listTools(await guardFor(connection), connection),
    call: async (connection, name, input) =>
      callTool(await guardFor(connection), { connection, name, input }),
    close: () => {
      rmSync(scratch, { recursive: true, force: true })
    },
  }
}
