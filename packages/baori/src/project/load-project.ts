import { existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

import {
  checkManifest,
  connectionsFormat,
  explain,
  type AgentManifest,
  type Connections,
} from '@baori/contract'

import { connectionsInConfig } from '../errors/config/connections.js'
import { invalidManifest, missingManifest } from '../errors/declarations.js'
import { connectionCalls, type ConnectionCalls } from './connection-calls.js'
import type { BaoriConfig } from './define-config.js'
import {
  classFileOf,
  entryFilesOf,
  filesUnderApp,
  manifestFileOf,
  scanLayout,
  type AgentHome,
} from './layout.js'
import { storeFilesOf, type StoreHome, type StoreKind } from './store-files.js'
import { yamlOf } from './yaml-text.js'

/**
 * The project as the compiler sees it. The only way compile code reaches project files and the
 * layout of app/: the boundary is the project/ folder.
 */
export interface Project {
  readonly root: string
  readonly config: BaoriConfig
  /** The compiled connections of config/, given by the build; none when the project has no config/. */
  readonly connections: Connections
  readonly toolFiles: ReadonlySet<string>
  /** Every agent found under app/, sorted. */
  readonly agents: readonly string[]
  /** The shared fake files under app/fakes/, root-relative and sorted. */
  readonly fakeFiles: readonly string[]
  readonly manifest: (agent: string) => AgentManifest
  /** The folder under app/ holding the agent, never the module override of compileAgent. */
  readonly moduleOf: (agent: string) => string | undefined
  readonly manifestFile: (agent: string) => string
  readonly classFile: (agent: string) => string
  /** The files of entries/, root-relative and sorted, or undefined when the folder is missing. */
  readonly entryFiles: readonly string[] | undefined
  /** Where a memory or knowledge class of app/ lives, by kind and grant name. */
  readonly storeHome: (kind: StoreKind, name: string) => StoreHome | undefined
  /** A tool's file and its this.connection() calls, or undefined for a key with no sure file. */
  readonly connectionCalls: (tool: string) => (ConnectionCalls & { file: string }) | undefined
}

/** The connections of a project with no config/. */
const noConnections: Connections = { format: connectionsFormat, connections: {} }

function manifestOf(root: string, file: string): AgentManifest {
  const text = readFileSync(join(root, file), 'utf8')
  const checked = checkManifest(
    yamlOf(text, (problem, cause) => invalidManifest(file, problem, cause)),
  )
  if (!checked.ok) throw invalidManifest(file, explain(checked.problems).replace(/\n/g, '; '))
  return checked.value
}

async function configOf(root: string): Promise<BaoriConfig> {
  const file = join(root, 'baori.config.ts')
  if (!existsSync(file)) return {}
  const loaded = (await import(pathToFileURL(file).href)) as { readonly config?: object }
  if (loaded.config !== undefined && 'connections' in loaded.config) throw connectionsInConfig()
  return loaded.config ?? {}
}

/** Scans app/, then loads baori.config.ts, and gives a reader for each agent.yaml. */
export async function loadProject(
  root: string,
  connections: Connections = noConnections,
): Promise<Project> {
  const dir = resolve(root)
  const { agents, toolFiles, toolFileOf, fakeFiles } = scanLayout(dir)
  const homeOf = (agent: string): AgentHome => {
    const home = agents.get(agent)
    if (home === undefined) throw missingManifest(agent)
    return home
  }
  const manifestFile = (agent: string): string => manifestFileOf(homeOf(agent))
  const stores = storeFilesOf(filesUnderApp(dir))
  const cache = new Map<string, AgentManifest>()
  const manifest = (agent: string): AgentManifest => {
    const known = cache.get(agent) ?? manifestOf(dir, manifestFile(agent))
    cache.set(agent, known)
    return known
  }
  return {
    root: dir,
    config: await configOf(dir),
    connections,
    toolFiles,
    agents: [...agents.keys()].sort(),
    fakeFiles,
    manifest,
    moduleOf: (agent) => homeOf(agent).module,
    manifestFile,
    classFile: (agent) => classFileOf(dir, agent, homeOf(agent)),
    entryFiles: entryFilesOf(dir),
    storeHome: (kind, name) => stores.get(`${kind}:${name}`),
    connectionCalls: (tool) => {
      const file = toolFileOf.get(tool)
      if (file === undefined) return undefined
      return { file, ...connectionCalls(readFileSync(join(dir, file), 'utf8')) }
    },
  }
}

/** Loads the module that exports the agent class. */
export async function loadModule(file: string): Promise<Record<string, unknown>> {
  return (await import(pathToFileURL(file).href)) as Record<string, unknown>
}
