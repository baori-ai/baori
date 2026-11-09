import type { AgentManifest, Connection } from '@baori/contract'

import {
  connectionCall,
  connectionNotGranted,
  connectionUndeclared,
} from '../errors/config/grants.js'
import type { Declared } from '../errors/declarations.js'
import type { Project } from '../project/load-project.js'
import type { Tool } from '../steps/Tool.js'

/** A tool being resolved: the instance, its yaml name and who declares it. */
export interface ToolUse {
  readonly tool: Tool
  readonly name: string
  readonly who: Declared
}

/** A tool's declared connection, by name, with its compiled entry. */
export type ToolConnection = readonly [string, Connection]

const LITERAL_ONLY =
  "calls this.connection() with something other than one string literal. Write this.connection('<name>')"

function checkCalls(project: Project, use: ToolUse, declared: string | undefined): void {
  const calls = project.connectionCalls(use.name)
  if (calls === undefined) return
  if (calls.unread) throw connectionCall(calls.file, LITERAL_ONLY)
  const other = calls.names.find((name) => name !== declared)
  if (other === undefined) return
  if (declared === undefined) {
    throw connectionCall(
      calls.file,
      `calls this.connection('${other}') but declares no connection. ` +
        `Add static readonly connection = '${other}' to ${use.who.cls}`,
    )
  }
  throw connectionCall(
    calls.file,
    `declares the connection ${declared} but calls this.connection('${other}'). ` +
      `Call this.connection('${declared}'), or declare ${other}`,
  )
}

function declaredOf(project: Project, use: ToolUse): string | undefined {
  const declared: unknown = Reflect.get(use.tool.constructor, 'connection')
  if (declared === undefined || typeof declared === 'string') return declared
  const file = project.connectionCalls(use.name)?.file ?? use.who.cls
  throw connectionCall(
    file,
    "declares a connection that is not a string. Write static readonly connection = '<name>'",
  )
}

/**
 * The connection a tool declares, checked against its this.connection() calls, config/ and the
 * agent's grants at the tool's access. Read and write are separate grants.
 */
export function toolConnection(
  project: Project,
  manifest: AgentManifest,
  use: ToolUse,
): ToolConnection | undefined {
  const declared = declaredOf(project, use)
  checkCalls(project, use, declared)
  if (declared === undefined) return undefined
  const connection = project.connections.connections[declared]
  if (connection === undefined) {
    throw connectionUndeclared(project.connectionCalls(use.name)?.file ?? use.who.cls, declared)
  }
  const access = use.tool.access
  if (!(manifest.connections ?? []).includes(`${declared}:${access}`)) {
    throw connectionNotGranted(use.who, { tool: use.name, connection: declared, access })
  }
  return [declared, connection]
}
