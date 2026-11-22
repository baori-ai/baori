import { existsSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { Connections, ConnectorTool, ConnectorTools } from '@baori/contract'

import { packageFolder, type Project } from '../../project/load-project.js'
import { toolsTable, type ToolEntries } from '../compile-tools.js'
import { committedTools } from '../committed-tools.js'
import { grantName } from '../tool-name.js'

/** The file a module package keeps beside its package.json: the tools of the built-in connection its agents call. */
const builtinToolsFile = 'baori-tools.json'

/** The driver of the connection the guard serves in its own process. */
const BUILT_IN_DRIVER = 'baori'

interface BuiltinFile {
  readonly tools: Readonly<Record<string, Omit<ConnectorTool, 'connection'>>>
}

function namesOf(connections: Connections): string[] {
  return Object.entries(connections.connections)
    .filter(([, connection]) => connection.driver === BUILT_IN_DRIVER)
    .map(([name]) => name)
    .sort()
}

function fileOf(root: string, module: string): BuiltinFile | undefined {
  const file = join(packageFolder(root, module), builtinToolsFile)
  return existsSync(file) ? (JSON.parse(readFileSync(file, 'utf8')) as BuiltinFile) : undefined
}

/**
 * The tools of every built-in connection: the ones each module package of baori.config.ts keeps in
 * its baori-tools.json, under the name the project gave the connection. A project with no built-in
 * connection has none.
 */
export function builtinTools(
  root: string,
  connections: Connections,
  modules: readonly string[],
): ToolEntries {
  const names = namesOf(connections)
  if (names.length === 0) return []
  const held = modules.flatMap((module) => Object.entries(fileOf(root, module)?.tools ?? {}))
  return names.flatMap((connection) =>
    held.map(([tool, declared]): readonly [string, ConnectorTool] => [
      grantName(connection, tool),
      { ...declared, connection },
    ]),
  )
}

/** The committed tools of a project with the built-in connections' tools of its modules added. */
export function committedToolsOf(project: Project, connections: Connections): ConnectorTools {
  const table = committedTools(project.root, connections)
  const modules = project.config.modules ?? []
  return toolsTable(Object.entries(table.tools), builtinTools(project.root, connections, modules))
}
