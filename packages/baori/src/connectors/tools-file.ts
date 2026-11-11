import { existsSync, readFileSync, realpathSync } from 'node:fs'
import { join } from 'node:path'

import { checkTools, type ConnectorTools } from '@baori/contract'

import { toolsUnreadable } from '../errors/connectors/fakes.js'
import { pinnedFolder } from './mcp/pin-file.js'

/** The compiled connector tools, relative to the project root. */
export const compiledToolsFile = '.baori/tools.json'

/**
 * The two things under .baori the worker's sealed process may read: the compiled connector tools
 * and the committed folder of pins and recorded answers. Everything else there stays out of reach.
 */
export function connectorFiles(root: string): string[] {
  const project = realpathSync(root)
  const folder = join(project, pinnedFolder)
  return [join(project, compiledToolsFile), folder, join(folder, '*')]
}

/** The connector tools the build compiled, or nothing for a project that has none. */
export function compiledTools(root: string): ConnectorTools | undefined {
  const file = join(root, compiledToolsFile)
  if (!existsSync(file)) return undefined
  try {
    const checked = checkTools(JSON.parse(readFileSync(file, 'utf8')))
    if (checked.ok) return checked.value
  } catch {
    throw toolsUnreadable(compiledToolsFile)
  }
  throw toolsUnreadable(compiledToolsFile)
}
