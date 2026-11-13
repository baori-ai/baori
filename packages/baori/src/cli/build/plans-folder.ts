import { lstatSync, mkdirSync, readdirSync, rmSync } from 'node:fs'
import { join } from 'node:path'

import { plansFolderLink } from '../../errors/cli.js'
import { writeWhole } from './write-whole.js'

/** The plans folder, relative to the project root. */
export const plansFolder = '.baori/plans'

const fileOf = (agent: string): string => `${agent}.json`

export function realFolder(root: string, relative: string): void {
  const stat = lstatSync(join(root, relative), { throwIfNoEntry: false })
  if (stat?.isSymbolicLink() === true) throw plansFolderLink(relative)
  if (stat === undefined) mkdirSync(join(root, relative))
}

function removeStale(folder: string, kept: ReadonlySet<string>): void {
  for (const entry of readdirSync(folder, { withFileTypes: true })) {
    const isPlan = entry.name.endsWith('.json') && (entry.isFile() || entry.isSymbolicLink())
    if (isPlan && !kept.has(entry.name)) rmSync(join(folder, entry.name))
  }
}

/** The stable text of one plan on disk. */
const planText = (plan: unknown): string => `${JSON.stringify(plan, null, 2)}\n`

/** What one build writes, and whether it was the whole project, so a stale plan goes. */
export interface PlanWrite {
  readonly plans: readonly { readonly agent: string; readonly plan: unknown }[]
  readonly whole: boolean
}

/** The entries document, beside the plans folder. */
export const entriesFile = '.baori/entries.json'

/** The hashed keys, beside the plans folder. */
export const keysFile = '.baori/keys.json'

/** The files of a project the guard reads beside the plans: the ways in, the keys, the connections and the tools. */
export const guardFiles = (root: string): GuardFiles => ({
  entries: join(root, entriesFile),
  keys: join(root, keysFile),
  connections: join(root, '.baori/connections.json'),
  tools: join(root, '.baori/tools.json'),
  store: process.env.BAORI_STORE === 'memory' ? 'memory' : join(root, 'storage/baori.db'),
  storeConfig: join(root, '.baori/store.json'),
})

/** Where the guard reads the ways in, the keys, the connections and the connector tools. */
export interface GuardFiles {
  readonly entries: string
  readonly keys: string
  readonly connections: string
  readonly tools: string
  /** The embedded store file, and the compiled store choice that moves the store to Postgres. */
  readonly store: string
  readonly storeConfig: string
}

/** Writes .baori/entries.json whole, never through a symbolic link. */
export function writeEntriesFile(root: string, text: string): void {
  realFolder(root, '.baori')
  writeWhole(join(root, entriesFile), text)
}

/** Writes direct .json files of the plans folder only, and never through a symbolic link. */
export function writePlans(root: string, { plans, whole }: PlanWrite): void {
  realFolder(root, '.baori')
  realFolder(root, plansFolder)
  const folder = join(root, plansFolder)
  for (const { agent, plan } of plans) writeWhole(join(folder, fileOf(agent)), planText(plan))
  if (whole) removeStale(folder, new Set(plans.map(({ agent }) => fileOf(agent))))
}
