import { pathToFileURL } from 'node:url'

import { takeRecorded, type GroupSettings, type ScheduleDraft } from '../../entries/recorder.js'

/** What the parent asks: the entries files in order, and each agent's class file. */
export interface EntriesRequest {
  readonly root: string
  readonly files: readonly string[]
  readonly agents: readonly { readonly name: string; readonly file: string }[]
}

/** One way in as the child saw it, with the file that registered it and the agent it names. */
export interface ChildRoute {
  readonly file: string
  readonly kind: string
  readonly agent: string | null
  readonly cls: string
  readonly path?: string
  readonly set?: string
  readonly group?: GroupSettings
  readonly schedule?: ScheduleDraft
  readonly source?: string
  readonly signedWith?: string
  readonly on?: readonly string[]
  readonly repeatWindow?: string
  readonly open: boolean
}

/** Why the child stopped: the file, and the catalog code when the entry API raised it. */
interface ChildProblem {
  readonly file: string
  readonly code?: string
  readonly message: string
}

/** The child's answer: every route in order, or the first problem. */
export type EntriesAnswer = { readonly routes: ChildRoute[] } | { readonly problem: ChildProblem }

const load = async (file: string): Promise<Record<string, unknown>> =>
  (await import(pathToFileURL(file).href)) as Record<string, unknown>

async function agentNames(request: EntriesRequest): Promise<Map<unknown, string>> {
  const names = new Map<unknown, string>()
  for (const { name, file } of request.agents) names.set((await load(file)).default, name)
  return names
}

function problemOf(file: string, error: unknown): ChildProblem {
  const message = error instanceof Error ? error.message : String(error)
  const code: unknown =
    typeof error === 'object' && error !== null ? Reflect.get(error, 'code') : undefined
  return typeof code === 'string' ? { file, code, message } : { file, message }
}

function routesOf(file: string, names: Map<unknown, string>): ChildRoute[] {
  return takeRecorded().map(({ agent, ...rest }) => ({
    ...rest,
    file,
    agent: names.get(agent) ?? null,
    cls: typeof agent === 'function' ? agent.name : typeof agent,
  }))
}

/** The child's work: load every agent, run every entries file in order, give the routes as JSON. */
export async function runEntriesChild(request: EntriesRequest): Promise<string> {
  const names = await agentNames(request)
  const routes: ChildRoute[] = []
  for (const file of request.files) {
    try {
      await load(`${request.root}/${file}`)
    } catch (error) {
      const answer: EntriesAnswer = { problem: problemOf(file, error) }
      return JSON.stringify(answer)
    }
    routes.push(...routesOf(file, names))
  }
  const answer: EntriesAnswer = { routes }
  return JSON.stringify(answer)
}
