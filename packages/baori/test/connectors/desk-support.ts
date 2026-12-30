import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import type { ConnectorTool } from '@baori/contract'

import { mcpTools, toolsTable } from '../../src/connectors/compile-tools.js'
import { openapiTools, type Choices } from '../../src/connectors/openapi/operations.js'
import { readSpec } from '../../src/connectors/openapi/read-spec.js'
import { main } from '../../src/cli/main.js'
import { copyOf, gitRepo, keep, said } from '../cli-support.js'
import { within } from '../config-support.js'
import type { Ran } from './support.js'

/** The checked-in API description of the desk fixture, as text. */
export const deskSpec = readFileSync(
  join(import.meta.dirname, '../__fixtures__/openapi/desk.json'),
  'utf8',
)

/** A description of one operation per given method on one path, as text. */
export function specOf(paths: object, more: object = {}): string {
  return JSON.stringify({ openapi: '3.1.0', paths, ...more })
}

/** The tools of a description written into a scratch project, by tool name. */
export function toolsOf(text: string, choices: Choices = {}): Promise<Map<string, ConnectorTool>> {
  const made = (root: string): Map<string, ConnectorTool> => {
    const entries = openapiTools(readSpec(root, 'desk', 'specs/desk.json'), choices)
    toolsTable(mcpTools({ format: 1, connections: {} }, []), entries)
    return new Map(entries.map(([name, tool]) => [name.slice('desk/'.length), tool]))
  }
  return within({ 'specs/desk.json': text }, async (root) => {
    await Promise.resolve()
    return made(root)
  })
}

/** One tool of a made table, which must hold it. */
export function toolIn(tools: ReadonlyMap<string, ConnectorTool>, name: string): ConnectorTool {
  const tool = tools.get(name)
  if (tool === undefined) throw new Error(`no tool ${name}`)
  return tool
}

/** A copy of the cli-shop project with one openapi connection and its description checked in. */
export interface DeskProject {
  readonly root: string
  readonly build: () => Promise<Ran>
  readonly run: (...args: string[]) => Promise<Ran>
  readonly file: (name: string) => string
  readonly drop: () => void
}

export function deskProject(settings = '', spec = deskSpec): DeskProject {
  const copy = copyOf('cli-shop')
  const { root } = copy
  gitRepo(root)
  mkdirSync(join(root, 'config'))
  mkdirSync(join(root, 'specs'))
  writeFileSync(join(root, 'specs/desk.json'), spec)
  writeFileSync(
    join(root, 'config/connections.ts'),
    `import { defineConnections, env } from '../../../../src/index.js'\n\nvoid env\n` +
      `export const c = defineConnections({ desk: { driver: 'openapi', ` +
      `spec: 'specs/desk.json'${settings} } })\n`,
  )
  writeFileSync(join(root, '.gitignore'), '.baori/*\n!.baori/pinned/\n.env\n')
  const run = async (...args: string[]): Promise<Ran> => {
    const io = keep(root)
    const refused = (): Promise<string> => Promise.reject(new Error('no guard is built here'))
    const code = await main(args, io, { buildGuard: refused })
    return { code, out: io.lines.join('\n'), err: said(io.errors) }
  }
  return {
    root,
    run,
    build: () => run('build'),
    file: (name) => readFileSync(join(root, name), 'utf8'),
    drop: copy.drop,
  }
}
