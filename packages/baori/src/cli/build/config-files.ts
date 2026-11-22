import { readFileSync, rmSync } from 'node:fs'
import { join } from 'node:path'

import type { ConnectorTools, Models } from '@baori/contract'

import { compileBrain } from '../../brain/define-brain.js'
import type { ConfigCompiled } from '../../compile/config/child-main.js'
import { configTypesText } from '../../connections/config-types.js'
import { envExampleText } from '../../connections/env-example.js'
import { toolsText } from '../../connectors/compile-tools.js'
import { connectorPackages } from '../../connectors/package/registry.js'
import { toolTypesText } from '../../connectors/tool-types.js'
import { compileLearning } from '../../learning/define-learning.js'
import { compileUsage } from '../../usage/define-usage.js'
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

/** Where each knowledge set and memory live, beside the plans folder: the file the guard's homes read. */
const usageFile = '.baori/usage.json'

/** Momo's settings, beside the plans folder, from config/learning.ts. */
const learningFile = '.baori/learning.json'

/** The Brain's settings, beside the plans folder, from config/brain.ts. */
const brainFile = '.baori/brain.json'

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

const jsonText = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

/** Writes a compiled file, or removes it when its config file declared nothing. */
function writeOrRemove(file: string, compiled: unknown): void {
  if (compiled === undefined) rmSync(file, { force: true })
  else writeChanged(file, jsonText(compiled))
}

/**
 * Writes .baori/usage.json every build, and .baori/learning.json and .baori/brain.json when
 * config/learning.ts and config/brain.ts declare them, each only when its text changed.
 */
function writeLaterConfigFiles(root: string, compiled: ConfigCompiled): void {
  const usage = compileUsage(compiled.usage, compiled.connections, connectorPackages(root))
  writeChanged(join(root, usageFile), jsonText(usage))
  const learning =
    compiled.learning === undefined
      ? undefined
      : compileLearning(compiled.learning, compiled.connections)
  writeOrRemove(join(root, learningFile), learning)
  const brain =
    compiled.brain === undefined ? undefined : compileBrain(compiled.brain, compiled.connections)
  writeOrRemove(join(root, brainFile), brain)
}

/** Writes the connections, store, sign-in, approvers, usage, learning and Brain files, config.d.ts and .env.example, each only when its text changed. */
export function writeConfigFiles(root: string, compiled: ConfigCompiled): void {
  realFolder(root, '.baori')
  writeLaterConfigFiles(root, compiled)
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
