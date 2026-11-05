import { lstatSync, mkdirSync, readdirSync, renameSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { plansFolderLink } from '../../errors/cli.js'

/** The plans folder, relative to the project root. */
export const plansFolder = '.baori/plans'

const fileOf = (agent: string): string => `${agent}.json`

function realFolder(root: string, relative: string): void {
  const stat = lstatSync(join(root, relative), { throwIfNoEntry: false })
  if (stat?.isSymbolicLink() === true) throw plansFolderLink(relative)
  if (stat === undefined) mkdirSync(join(root, relative))
}

/** One plan of the folder, written whole: the rename replaces a link in its place and never follows it. */
function writePlan(folder: string, agent: string, text: string): void {
  const held = join(folder, `.${fileOf(agent)}.${String(process.pid)}.tmp`)
  rmSync(held, { force: true })
  writeFileSync(held, text, { flag: 'wx' })
  renameSync(held, join(folder, fileOf(agent)))
}

function removeStale(folder: string, kept: ReadonlySet<string>): void {
  for (const entry of readdirSync(folder, { withFileTypes: true })) {
    const isPlan = entry.name.endsWith('.json') && (entry.isFile() || entry.isSymbolicLink())
    if (isPlan && !kept.has(entry.name)) rmSync(join(folder, entry.name))
  }
}

/** The stable text of one plan on disk. */
export const planText = (plan: unknown): string => `${JSON.stringify(plan, null, 2)}\n`

/** What one build writes, and whether it was the whole project, so a stale plan goes. */
export interface PlanWrite {
  readonly plans: readonly { readonly agent: string; readonly plan: unknown }[]
  readonly whole: boolean
}

/** Writes direct .json files of the plans folder only, and never through a symbolic link. */
export function writePlans(root: string, { plans, whole }: PlanWrite): void {
  realFolder(root, '.baori')
  realFolder(root, plansFolder)
  const folder = join(root, plansFolder)
  for (const { agent, plan } of plans) writePlan(folder, agent, planText(plan))
  if (whole) removeStale(folder, new Set(plans.map(({ agent }) => fileOf(agent))))
}
