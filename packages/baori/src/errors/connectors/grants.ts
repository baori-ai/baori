import { BuildError } from '../BuildError.js'
import type { Declared } from '../declarations.js'

/** A connector tool as a flow uses it: its grant name, its connection and its access. */
export interface UsedTool {
  readonly name: string
  readonly connection: string
  readonly access: 'read' | 'write'
}

export function connectorNotGranted(declared: Declared, tool: UsedTool): BuildError {
  return new BuildError(
    'connector-not-granted',
    `${declared.agent} uses the connector tool ${tool.name} of connection ${tool.connection}, ` +
      `but ${declared.manifest} does not grant it. Add ${tool.name}: ${tool.access} under ` +
      `tools: and ${tool.connection}:${tool.access} under connections:`,
  )
}

export function connectorGrantAccess(declared: Declared, tool: UsedTool): BuildError {
  const granted = tool.access === 'write' ? 'read' : 'write'
  const why =
    tool.access === 'write'
      ? `it is a write: connection ${tool.connection} does not mark it read. Grant it as ` +
        'write, or mark it read in config/connections.ts when it only reads'
      : `connection ${tool.connection} marks it read, and a grant cannot widen that. Grant ` +
        'it as read'
  return new BuildError(
    'connector-grant-access',
    `${declared.manifest} grants ${declared.agent} the connector tool ${tool.name} as ` +
      `${granted}, but ${why}.`,
  )
}

/** A grant line of an agent that names a tool its connection does not have. */
export interface StrayGrant {
  readonly agent: string
  readonly manifest: string
  readonly name: string
  readonly connection: string
  readonly known: readonly string[]
}

export function connectorGrantUnknown(grant: StrayGrant): BuildError {
  const has = grant.known.length === 0 ? 'has no tools' : `has ${grant.known.join(', ')}`
  return new BuildError(
    'connector-grant-unknown',
    `${grant.manifest} grants ${grant.agent} the tool ${grant.name}, but connection ` +
      `${grant.connection} ${has}, and none of that name. If the server dropped or renamed the ` +
      'tool, it is gone from the pinned list: remove the line under tools:, or fix the name.',
  )
}

/** A grant line naming a tool the connection's source block names, which only a knowledge sync calls. */
export function connectorGrantSourceOnly(
  agent: string,
  manifest: string,
  name: string,
): BuildError {
  return new BuildError(
    'connector-grant-source-only',
    `${manifest} grants ${agent} the tool ${name}, which its connection reads only as a knowledge set's source, ` +
      'so an agent cannot call it. Ask the knowledge set in the flow, or remove the line under tools:.',
  )
}

/** A customer agent's agent.yaml that grants a tool of the built-in baori connection. */
export function connectorBuiltinCustomer(
  agent: string,
  manifest: string,
  name: string,
): BuildError {
  return new BuildError(
    'connector-builtin-customer',
    `${manifest} grants ${agent} the tool ${name} of the built-in baori connection, but only the agents of ` +
      'an installed Baori module (Momo, the Brain) may use it. Remove the line under tools:.',
  )
}
