import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { makeBadName, makeFolderTaken } from '../../errors/connectors/packages.js'
import type { Io } from '../io.js'
import { connectorFiles, type Scaffold } from './connector-files.js'
import { connectorFilesFrom, leftForAPerson } from './connector-from.js'
import { connectorFilesMcp } from './connector-mcp.js'
import { packageWords } from './packages/package-stubs.js'
import { withOwnStubs } from './packages/write-package.js'

/** The usage of baori make:connector, for its refusals and its help. */
export const usage =
  'baori make:connector <name> [--scope <scope>] [--from <API description> [--only <operationId,...>]]'
const NAME = /^[a-z][a-z0-9-]{0,48}[a-z0-9]$/u
const SCOPE = /^[a-z0-9][a-z0-9._-]*$/u

/** What baori make:connector was asked for: the driver id, the package name and where it starts from. */
export interface Asked extends Scaffold {
  readonly from?: string
  readonly only?: readonly string[]
  readonly mcp?: string
}

const options = {
  scope: { type: 'string' },
  from: { type: 'string' },
  only: { type: 'string' },
  mcp: { type: 'string' },
} as const

function parsedOf(args: readonly string[]) {
  try {
    return parseArgs({ args: [...args], options, allowPositionals: true })
  } catch {
    throw badFlag(
      'baori make:connector takes a name, --scope, --from, --only and --mcp only',
      usage,
    )
  }
}

function startOf(values: {
  from?: string
  only?: string
  mcp?: string
}): Pick<Asked, 'from' | 'only' | 'mcp'> {
  if (values.mcp !== undefined && values.from !== undefined) {
    throw badFlag('baori make:connector takes --from or --mcp, not both', usage)
  }
  if (values.only !== undefined && values.from === undefined) {
    throw badFlag('baori make:connector takes --only only with --from', usage)
  }
  return {
    ...(values.from !== undefined && { from: values.from }),
    ...(values.mcp !== undefined && { mcp: values.mcp }),
    ...(values.only !== undefined && { only: values.only.split(',').map((one) => one.trim()) }),
  }
}

/** What baori make:connector was asked for: the driver id and the package name it gives. */
export function scaffoldOf(args: readonly string[]): Asked {
  const parsed = parsedOf(args)
  const [driver = '', ...more] = parsed.positionals
  if (more.length > 0) throw badFlag('baori make:connector takes one name', usage)
  const { scope } = parsed.values
  if (!NAME.test(driver) || driver.includes('--')) throw makeBadName('name', driver)
  const start = startOf(parsed.values)
  if (scope === undefined) return { driver, name: `@baori/connector-${driver}`, ...start }
  if (!SCOPE.test(scope)) throw makeBadName('scope', scope)
  return { driver, name: `@${scope}/baori-connector-${driver}`, outside: true, ...start }
}

/**
 * baori make:connector: writes a new connector package, from fixed templates, into the folder
 * connector-<name> under where it runs and nowhere else. A folder that is there is never touched.
 * It ends by saying where the package is and the one command that runs the suite on it.
 */
export function makeConnectorCommand(scaffold: Asked, io: Io): number {
  const folder = `connector-${scaffold.driver}`
  const target = join(io.cwd, folder)
  if (existsSync(target)) throw makeFolderTaken(folder)
  const { from, only } = scaffold
  const files =
    scaffold.mcp !== undefined
      ? connectorFilesMcp(scaffold, scaffold.mcp)
      : from === undefined
        ? connectorFiles(scaffold)
        : connectorFilesFrom(scaffold, { cwd: io.cwd, file: from, ...(only && { only }) })
  const own = withOwnStubs(io.cwd, {
    kind: 'connector',
    files,
    base: connectorFiles(scaffold),
    words: packageWords(scaffold),
  })
  for (const [file, text] of Object.entries(own)) {
    mkdirSync(dirname(join(target, file)), { recursive: true })
    writeFileSync(join(target, file), text, { flag: 'wx' })
  }
  const what =
    scaffold.mcp !== undefined
      ? `the MCP server ${scaffold.mcp} and no tool pinned yet`
      : from === undefined
        ? 'one example tool'
        : `its tools made from ${from}`
  io.out(`Wrote the connector package ${scaffold.name} to ${folder}/, with ${what}.`)
  if (from !== undefined) for (const line of leftForAPerson(scaffold)) io.out(line)
  io.out(`Run the connector suite on it: npm test --prefix ${folder}`)
  return 0
}
