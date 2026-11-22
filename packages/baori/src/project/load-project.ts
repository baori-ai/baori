import { existsSync, readFileSync } from 'node:fs'
import { dirname, join, relative, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

import {
  checkManifest,
  connectionsFormat,
  explain,
  type AgentManifest,
  type Connections,
} from '@baori/contract'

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
  /** The agents of the module packages baori.config.ts names, loaded read only. */
  readonly readOnlyAgents?: ReadonlySet<string>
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

/** Whether a folder holds a package; a folder the sealed child may not read holds none it can use. */
function holdsPackage(folder: string): boolean {
  try {
    return existsSync(join(folder, 'package.json'))
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ERR_ACCESS_DENIED') return false
    throw error
  }
}

/** The folder of an installed package, found in node_modules from the project upwards. */
export function packageFolder(root: string, name: string): string {
  for (let at = root; ; at = dirname(at)) {
    const folder = join(at, 'node_modules', name)
    if (holdsPackage(folder)) return folder
    if (dirname(at) === at) {
      throw new Error(
        `baori.config.ts names the module ${name} in modules, which is not installed. Run npm install ${name}.`,
      )
    }
  }
}

/** The agents under app/ of each module package, each home relative to the project. */
function moduleAgents(root: string, modules: readonly string[]): Map<string, AgentHome> {
  const found = new Map<string, AgentHome>()
  for (const name of modules) {
    const folder = packageFolder(root, name)
    for (const [agent, home] of scanLayout(folder).agents) {
      found.set(agent, { ...home, dir: relative(root, join(folder, home.dir)) })
    }
  }
  return found
}

/** Reads an agent's home, refusing an agent with no agent.yaml. */
const homeReader =
  (agents: ReadonlyMap<string, AgentHome>) =>
  (agent: string): AgentHome => {
    const home = agents.get(agent)
    if (home === undefined) throw missingManifest(agent)
    return home
  }

/** The project's own agents over the module agents, and the module agents it does not override. */
function agentsWithModules(
  dir: string,
  own: ReadonlyMap<string, AgentHome>,
  modules: readonly string[],
): { agents: Map<string, AgentHome>; readOnlyAgents: Set<string> } {
  const found = moduleAgents(dir, modules)
  return {
    agents: new Map([...found, ...own]),
    readOnlyAgents: new Set([...found.keys()].filter((agent) => !own.has(agent))),
  }
}

/**
 * Scans app/ and gives a reader for each agent.yaml. baori.config.ts is never imported here: the
 * sealed config child reads it, and its config export comes in as data.
 */
export function loadProject(
  root: string,
  connections: Connections = noConnections,
  config: BaoriConfig = {},
): Promise<Project> {
  const dir = resolve(root)
  const own = scanLayout(dir)
  const { toolFiles, toolFileOf, fakeFiles } = own
  const { agents, readOnlyAgents } = agentsWithModules(dir, own.agents, config.modules ?? [])
  const homeOf = homeReader(agents)
  const manifestFile = (agent: string): string => manifestFileOf(homeOf(agent))
  const stores = storeFilesOf(filesUnderApp(dir))
  const cache = new Map<string, AgentManifest>()
  const manifest = (agent: string): AgentManifest => {
    const known = cache.get(agent) ?? manifestOf(dir, manifestFile(agent))
    cache.set(agent, known)
    return known
  }
  return Promise.resolve({
    root: dir,
    config,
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
    ...(readOnlyAgents.size > 0 && { readOnlyAgents }),
  })
}

/** Loads the module that exports the agent class. */
export async function loadModule(file: string): Promise<Record<string, unknown>> {
  return (await import(pathToFileURL(file).href)) as Record<string, unknown>
}
