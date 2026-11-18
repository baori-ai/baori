import { readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'

import type { ConnectorTools, Models } from '@baori/contract'

import type { ConfigCompiled } from '../../compile/config/child-main.js'
import { configTypesText } from '../../connections/config-types.js'
import { envExampleText } from '../../connections/env-example.js'
import { toolsText } from '../../connectors/compile-tools.js'
import { toolTypesText } from '../../connectors/tool-types.js'
import { realFolder } from './plans-folder.js'
import { writeWhole } from './write-whole.js'

/** The compiled connections, beside the plans folder: the file the guard and doctor read. */
export const connectionsFile = '.baori/connections.json'

/** The compiled approvers, beside the plans folder: the file the guard reads read-only. */
const approversFile = '.baori/approvers.json'

/** The compiled sign-in issuers, beside the plans folder: the file the guard trusts callers by. */
const signInFile = '.baori/signin.json'

/** The compiled store choice, beside the plans folder: the Postgres connection the guard keeps its store in. */
export const storeFile = '.baori/store.json'

/** The compiled models, beside the plans folder: the file the guard reads with --models-live. */
export const modelsFile = '.baori/models.json'

/** The editor's types for connection names and env keys, beside the plans folder. */
const configTypesFile = '.baori/config.d.ts'

/** The empty env keys a person copies to .env, at the project root and committed. */
const envExampleFile = '.env.example'

function textOf(file: string): string | undefined {
  try {
    return readFileSync(file, 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw error
  }
}

function writeChanged(file: string, text: string): void {
  if (textOf(file) === text) return
  writeWhole(file, text)
}

/** Writes the connections, store, sign-in and approvers files, config.d.ts and .env.example, each only when its text changed. */
export function writeConfigFiles(root: string, compiled: ConfigCompiled): void {
  realFolder(root, '.baori')
  writeChanged(join(root, connectionsFile), `${JSON.stringify(compiled.connections, null, 2)}\n`)
  writeChanged(join(root, configTypesFile), configTypesText(compiled))
  writeChanged(join(root, envExampleFile), envExampleText(compiled.keys))
  if (compiled.compiledStore === undefined) rmSync(join(root, storeFile), { force: true })
  else writeChanged(join(root, storeFile), `${JSON.stringify(compiled.compiledStore, null, 2)}\n`)
  if (compiled.signIn === undefined) rmSync(join(root, signInFile), { force: true })
  else writeChanged(join(root, signInFile), `${JSON.stringify(compiled.signIn, null, 2)}\n`)
  if (compiled.compiledApprovers === undefined) return
  writeChanged(
    join(root, approversFile),
    `${JSON.stringify(compiled.compiledApprovers, null, 2)}\n`,
  )
}

/** The compiled connector tools, beside the plans folder: the file the worker, doctor and the guard read. */
export const toolsFile = '.baori/tools.json'

/** The editor's types for connector tool names, beside the plans folder. */
const toolTypesFile = '.baori/tools.d.ts'

/**
 * Writes the connector tools and their types, each only when its text changed. A project with no connector tool gets no
 * file, and one that had tools before gets the empty table.
 */
export function writeToolsFile(root: string, tools: ConnectorTools): void {
  const file = join(root, toolsFile)
  if (Object.keys(tools.tools).length === 0 && textOf(file) === undefined) return
  writeChanged(file, toolsText(tools))
  writeChanged(join(root, toolTypesFile), toolTypesText(tools))
}

/** Writes the models file, only when its text changed. */
export function writeModelsFile(root: string, models: Models): void {
  writeChanged(join(root, modelsFile), `${JSON.stringify(models, null, 2)}\n`)
}
