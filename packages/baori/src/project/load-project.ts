import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { basename, join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { parse } from 'yaml'

import { checkManifest, explain, type AgentManifest } from '@baori/contract'

import { invalidManifest, missingManifest } from '../errors/declarations.js'
import { kebabCase } from '../names.js'
import type { BaoriConfig } from './define-config.js'

/** The project as the compiler sees it. The only place that reads project files. */
export interface Project {
  readonly root: string
  readonly config: BaoriConfig
  readonly toolFiles: ReadonlySet<string>
  readonly manifest: (agent: string) => AgentManifest
}

function manifestOf(root: string, agent: string): AgentManifest {
  const file = join(root, 'agents', agent, 'agent.yaml')
  if (!existsSync(file)) throw missingManifest(agent)
  const checked = checkManifest(parse(readFileSync(file, 'utf8')))
  if (!checked.ok) throw invalidManifest(agent, explain(checked.problems).replace(/\n/g, '; '))
  return checked.value
}

async function configOf(root: string): Promise<BaoriConfig> {
  const file = join(root, 'baori.config.ts')
  if (!existsSync(file)) return {}
  const loaded = (await import(pathToFileURL(file).href)) as { readonly config?: BaoriConfig }
  return loaded.config ?? {}
}

function toolFilesOf(root: string): Set<string> {
  const dir = join(root, 'tools')
  if (!existsSync(dir)) return new Set()
  const files = readdirSync(dir).filter((file) => file.endsWith('.ts'))
  return new Set(files.map((file) => kebabCase(basename(file, '.ts'))))
}

/** Loads baori.config.ts, the tool files and a reader for each agent.yaml. */
export async function loadProject(root: string): Promise<Project> {
  const dir = resolve(root)
  const cache = new Map<string, AgentManifest>()
  const manifest = (agent: string): AgentManifest => {
    const known = cache.get(agent) ?? manifestOf(dir, agent)
    cache.set(agent, known)
    return known
  }
  return { root: dir, config: await configOf(dir), toolFiles: toolFilesOf(dir), manifest }
}

/** Loads the module that exports the agent class. */
export async function loadModule(file: string): Promise<Record<string, unknown>> {
  return (await import(pathToFileURL(file).href)) as Record<string, unknown>
}
