import { extname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { catalogCodes, type CatalogCode } from '../../errors/codes.js'
import { BuildError } from '../../errors/BuildError.js'
import {
  entriesFileFailed,
  entriesFolderMissing,
  syncUngranted,
  unknownEntryAgent,
} from '../../errors/entries.js'
import type { Project } from '../../project/load-project.js'
import { reasonOf } from '../evaluate/child-failure.js'
import { runSealed } from '../sealed/sealed-node.js'
import type { ChildRoute, EntriesAnswer } from './child-main.js'

const childEntry = fileURLToPath(
  new URL(`./child-entry${extname(fileURLToPath(import.meta.url))}`, import.meta.url),
)

const routedKinds = new Set(['http', 'mcp', 'schedule'])

const routed = (kind: string): boolean => routedKinds.has(kind) || kind.startsWith('webhook:')

/** A route the child found, its agent named. */
export type FoundRoute = ChildRoute & { readonly agent: string }

function checkFolder(project: Project): void {
  if (project.entryFiles !== undefined) return
  for (const agent of project.agents) {
    const kinds = (project.manifest(agent).entry ?? []).filter(routed)
    if (kinds.length > 0) throw entriesFolderMissing(agent, kinds, project.manifestFile(agent))
  }
}

const isCode = (code: string | undefined): code is CatalogCode =>
  (catalogCodes as readonly string[]).includes(code ?? '')

/** The first agent, by name, whose agent.yaml grants the set: its month budget pays for the sync's embeddings. */
function syncAgent(project: Project, route: ChildRoute): string {
  const set = route.set ?? ''
  const granted = (agent: string): boolean =>
    (project.manifest(agent).knowledge ?? []).some((grant) => grant.split(':')[0] === set)
  const agent = [...project.agents].sort().find(granted)
  if (agent === undefined) throw syncUngranted(route.file, set)
  return agent
}

function named(project: Project, routes: readonly ChildRoute[]): FoundRoute[] {
  return routes.map((route) => {
    if (route.kind === 'sync') return { ...route, agent: syncAgent(project, route) }
    if (route.agent === null) throw unknownEntryAgent(route.file, route.cls)
    return { ...route, agent: route.agent }
  })
}

async function answerOf(
  project: Project,
  files: readonly string[],
  limitMs: number,
): Promise<EntriesAnswer> {
  const agents = project.agents.map((name) => ({
    name,
    file: join(project.root, project.classFile(name)),
  }))
  try {
    const request = { root: project.root, files, agents }
    return JSON.parse(
      await runSealed({ root: project.root, entry: childEntry, request, limitMs }),
    ) as EntriesAnswer
  } catch (error) {
    throw entriesFileFailed(files.join(', '), reasonOf(error, project.root))
  }
}

/** Runs every entries file in the sealed child and gives the routes in order, or stops naming the file. */
export async function readEntries(project: Project, limitMs = 10_000): Promise<FoundRoute[]> {
  checkFolder(project)
  const files = project.entryFiles ?? []
  if (files.length === 0) return []
  const answer = await answerOf(project, files, limitMs)
  if ('routes' in answer) return named(project, answer.routes)
  const { file, code, message } = answer.problem
  if (isCode(code)) throw new BuildError(code, `In ${file}: ${message}`)
  throw entriesFileFailed(file, message.split('\n')[0] ?? message)
}
