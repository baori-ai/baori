import {
  cpSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { parse } from 'yaml'

import { toolsFormat, type Connections, type ConnectorTools } from '@baori/contract'

import { brainTools } from '../src/index.ts'

const here = fileURLToPath(new URL('.', import.meta.url))
export const appFolder = join(here, '../app/brain')

export const agents = ['intake', 'watch', 'brief'] as const
export type AgentName = (typeof agents)[number]

export interface Manifest {
  readonly name: string
  readonly connections?: readonly string[]
  readonly tools?: Readonly<Record<string, 'read' | 'write'>>
  readonly entry?: readonly string[]
}

export const manifestOf = (agent: AgentName): Manifest =>
  parse(readFileSync(join(appFolder, 'agents', agent, 'agent.yaml'), 'utf8')) as Manifest

export const connections: Connections = {
  format: 1,
  connections: { baori: { driver: 'baori', settings: {}, env: [] } },
}

export const toolTable = (): ConnectorTools =>
  ({ format: toolsFormat, tools: brainTools() }) as unknown as ConnectorTools

/** The config of a project that lists the Brain as a module, which is how its agents may use the baori connection. */
export const configOfThePilot = { modules: ['@baori/brain'] }

/** A project that installs the Brain as a module package, the way a customer's project does. */
export function copyOfThePilot(): { readonly root: string; readonly drop: () => void } {
  const root = mkdtempSync(join(here, 'tmp-'))
  mkdirSync(join(root, 'app'), { recursive: true })
  mkdirSync(join(root, 'node_modules/@baori'), { recursive: true })
  mkdirSync(join(root, 'vendor/brain/app'), { recursive: true })
  cpSync(appFolder, join(root, 'vendor/brain/app/brain'), { recursive: true })
  writeFileSync(
    join(root, 'vendor/brain/package.json'),
    '{ "name": "@baori/brain", "version": "0.1.0", "type": "module" }\n',
  )
  symlinkSync(join(root, 'vendor/brain'), join(root, 'node_modules/@baori/brain'), 'dir')
  writeFileSync(join(root, 'package.json'), '{ "name": "pilot-copy", "type": "module" }\n')
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}
