import type { Connections } from '@baori/contract'

import type { ToolEntries } from '../compile-tools.js'
import { openapiTools } from './operations.js'
import { readSpec } from './read-spec.js'

/** The openapi connections of a project, sorted by name. */
export function openapiConnections(connections: Connections): string[] {
  return Object.entries(connections.connections)
    .filter(([, { driver }]) => driver === 'openapi')
    .map(([name]) => name)
    .sort()
}

/**
 * The tools of every openapi connection, from the checked-in API descriptions alone: one tool per
 * operation, the same every time, with no server and no model asked.
 */
export function describedTools(root: string, connections: Connections): ToolEntries {
  return openapiConnections(connections).flatMap((name) => {
    const settings = connections.connections[name]?.settings ?? {}
    return openapiTools(readSpec(root, name, settings.spec), settings)
  })
}
