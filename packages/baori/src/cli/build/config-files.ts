import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import type { ConfigCompiled } from '../../compile/config/child-main.js'
import { configTypesText } from '../../connections/config-types.js'
import { envExampleText } from '../../connections/env-example.js'
import { realFolder } from './plans-folder.js'
import { writeWhole } from './write-whole.js'

/** The compiled connections, beside the plans folder: the file the guard and doctor read. */
export const connectionsFile = '.baori/connections.json'

/** The editor's types for connection names and env keys, beside the plans folder. */
export const configTypesFile = '.baori/config.d.ts'

/** The empty env keys a person copies to .env, at the project root and committed. */
export const envExampleFile = '.env.example'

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

/** Writes the connections file, config.d.ts and .env.example, each only when its text changed. */
export function writeConfigFiles(root: string, compiled: ConfigCompiled): void {
  realFolder(root, '.baori')
  writeChanged(join(root, connectionsFile), `${JSON.stringify(compiled.connections, null, 2)}\n`)
  writeChanged(join(root, configTypesFile), configTypesText(compiled))
  writeChanged(join(root, envExampleFile), envExampleText(compiled.keys))
}
