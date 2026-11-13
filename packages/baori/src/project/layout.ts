import { readdirSync, statSync } from 'node:fs'
import { basename, join, relative, sep } from 'node:path'

import {
  agentClash,
  misplacedAgent,
  misplacedFakes,
  missingClassFile,
  noAppFolder,
  reservedModule,
  toolClash,
} from '../errors/layout.js'
import { pascalCase } from '../names.js'
import { readToolFile } from './tool-classes.js'

/** The kind folders of decision 46 rule 3. A folder with one of these names is never a module. */
const kindFolders = [
  'agents',
  'steps',
  'tools',
  'approvals',
  'notifications',
  'events',
  'listeners',
  'checkpoints',
  'schemas',
  'prompts',
  'lib',
  'fakes',
  'memory',
  'knowledge',
] as const

/** Where one agent lives: its folder relative to the root and the module that folder is in. */
export interface AgentHome {
  readonly dir: string
  readonly module: string | undefined
}

/** What a scan of app/ found, with every layout refusal already made. */
export interface Layout {
  readonly agents: ReadonlyMap<string, AgentHome>
  readonly toolFiles: ReadonlySet<string>
  /** The file of each tool key a class gives for sure, root-relative. */
  readonly toolFileOf: ReadonlyMap<string, string>
  readonly fakeFiles: readonly string[]
}

const MANIFEST = 'agent.yaml'
const NOT_A_TOOL_FILE = /\.(test|spec|d)\.ts$/

const isKind = (folder: string): boolean => (kindFolders as readonly string[]).includes(folder)

/** Every file under app/, root-relative and sorted, refusing a project with no app/. */
export function filesUnderApp(root: string): string[] {
  const app = join(root, 'app')
  if (statSync(app, { throwIfNoEntry: false })?.isDirectory() !== true) {
    throw noAppFolder(basename(root))
  }
  return readdirSync(app, { withFileTypes: true, recursive: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(root, join(entry.parentPath, entry.name)).split(sep).join('/'))
    .sort()
}

function homeOf(file: string): { name: string; home: AgentHome } {
  const parts = file.split('/')
  const [, first = '', second = '', third = ''] = parts
  if (parts.length === 4 && first === 'agents') {
    return { name: second, home: { dir: `app/agents/${second}`, module: undefined } }
  }
  if (parts.length !== 5 || second !== 'agents') throw misplacedAgent(file)
  if (isKind(first)) throw reservedModule(file, first)
  return { name: third, home: { dir: `app/${first}/agents/${third}`, module: first } }
}

function agentsOf(files: readonly string[]): Map<string, AgentHome> {
  const agents = new Map<string, AgentHome>()
  for (const file of files.filter((path) => path.endsWith(`/${MANIFEST}`))) {
    const { name, home } = homeOf(file)
    const known = agents.get(name)
    if (known !== undefined) throw agentClash(name, [`${known.dir}/${MANIFEST}`, file])
    agents.set(name, home)
  }
  return agents
}

function isToolFile(file: string): boolean {
  const parts = file.split('/')
  if (!file.endsWith('.ts') || NOT_A_TOOL_FILE.test(file) || parts.at(-2) !== 'tools') return false
  if (parts.length === 3) return true
  if (parts.length !== 4) return false
  const folder = parts[1] ?? ''
  if (isKind(folder)) throw reservedModule(file, folder)
  return true
}

function toolKeysOf(root: string, files: readonly string[]): [Set<string>, Map<string, string>] {
  const owners = new Map<string, string>()
  const loose = new Set<string>()
  for (const file of files.filter(isToolFile)) {
    const read = readToolFile(join(root, file))
    read.loose.forEach((key) => loose.add(key))
    for (const key of read.sure) {
      const owner = owners.get(key)
      if (owner !== undefined) throw toolClash(key, [owner, file])
      owners.set(key, file)
    }
  }
  return [new Set([...owners.keys(), ...loose]), owners]
}

/** The shared fake files, sorted, refusing a fake inside a module: fakes are shared only. */
function fakeFilesOf(files: readonly string[]): string[] {
  const misplaced = files.find((file) => {
    const [, folder = '', kind] = file.split('/')
    return kind === 'fakes' && file.split('/').length > 3 && !isKind(folder)
  })
  if (misplaced !== undefined) throw misplacedFakes(misplaced)
  return files.filter((file) => {
    const parts = file.split('/')
    return (
      parts.length === 3 &&
      parts[1] === 'fakes' &&
      file.endsWith('.ts') &&
      !NOT_A_TOOL_FILE.test(file)
    )
  })
}

/** Scans app/ without importing anything, and refuses a layout Baori cannot read. */
export function scanLayout(root: string): Layout {
  const files = filesUnderApp(root)
  const agents = agentsOf(files)
  const [toolFiles, toolFileOf] = toolKeysOf(root, files)
  return { agents, toolFiles, toolFileOf, fakeFiles: fakeFilesOf(files) }
}

/** The root-relative path of an agent's class file, compared with the exact folder listing. */
export function classFileOf(root: string, agent: string, home: AgentHome): string {
  const cls = pascalCase(agent)
  const file = `${home.dir}/${cls}.ts`
  const listing = readdirSync(join(root, home.dir))
  if (listing.includes(`${cls}.ts`)) return file
  throw missingClassFile({ agent, file, cls, leftover: listing.includes('agent.ts') })
}

/** The root-relative path of an agent's manifest. */
export const manifestFileOf = (home: AgentHome): string => `${home.dir}/${MANIFEST}`

/** The files in entries/ the build loads, root-relative and sorted; test files are never loaded. */
export function entryFilesOf(root: string): readonly string[] | undefined {
  const folder = join(root, 'entries')
  if (statSync(folder, { throwIfNoEntry: false })?.isDirectory() !== true) return undefined
  return readdirSync(folder)
    .filter((name) => name.endsWith('.ts') && !NOT_A_TOOL_FILE.test(name))
    .sort()
    .map((name) => `entries/${name}`)
}
