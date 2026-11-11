import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { parseArgs } from 'node:util'

import { badFlag } from '../../errors/cli.js'
import { makeBadName, makeFolderTaken } from '../../errors/connectors/packages.js'
import type { Io } from '../io.js'
import { connectorFiles, type Scaffold } from './connector-files.js'

const usage = 'baori make:connector <name>'
const NAME = /^[a-z][a-z0-9-]{0,48}[a-z0-9]$/u

/** What baori make:connector was asked for: the driver id and the package name it gives. */
export function scaffoldOf(args: readonly string[]): Scaffold {
  let parsed
  try {
    parsed = parseArgs({ args: [...args], options: {}, allowPositionals: true })
  } catch {
    throw badFlag('baori make:connector takes a name only', usage)
  }
  const [driver = '', ...more] = parsed.positionals
  if (more.length > 0) throw badFlag('baori make:connector takes one name', usage)
  if (!NAME.test(driver) || driver.includes('--')) throw makeBadName(driver)
  return { driver, name: `@baori/connector-${driver}` }
}

/**
 * baori make:connector: writes a new connector package, from fixed templates, into the folder
 * connector-<name> under where it runs and nowhere else. A folder that is there is never touched.
 * It ends by saying where the package is and the one command that runs the suite on it.
 */
export function makeConnectorCommand(scaffold: Scaffold, io: Io): number {
  const folder = `connector-${scaffold.driver}`
  const target = join(io.cwd, folder)
  if (existsSync(target)) throw makeFolderTaken(folder)
  for (const [file, text] of Object.entries(connectorFiles(scaffold))) {
    mkdirSync(dirname(join(target, file)), { recursive: true })
    writeFileSync(join(target, file), text, { flag: 'wx' })
  }
  io.out(`Wrote the connector package ${scaffold.name} to ${folder}/, with one example tool.`)
  io.out(`Run the connector suite on it: npm test --prefix ${folder}`)
  return 0
}
