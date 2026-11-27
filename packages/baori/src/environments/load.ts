/**
 * Reads the environments file (I23), .baori/config/environments.json. The file is a wish the CLI turns into a trust
 * policy update; the server never reads it. Unknown keys are refused, a branch route to production, prod or live is
 * refused with environment_name_reserved, and a fixed route target names a listed environment. An absent file means
 * one environment named for the current target. It needs no .egret/ folder.
 */
import { readFile } from 'node:fs/promises'
import { join } from 'node:path'

import { checkEnvironments, type EnvironmentsDoc } from '@baori/contract'

import { EnvironmentsRefusal, isReserved, isTemplate } from './names.js'

/** Where the environments file lives in a project. */
export const environmentsPath = '.baori/config/environments.json'

const fixIt = `Fix ${environmentsPath}, then run the command again.`

/** The one environment of a project with no environments file: production rules for a production target. */
function defaultEnvironments(target: string): EnvironmentsDoc {
  const rules = isReserved(target) ? 'production' : 'test'
  return {
    schema_version: '1.0.0',
    doc_type: 'baori.environments',
    environments: { [target]: { rules } },
  }
}

const textOf = async (root: string): Promise<string | undefined> => {
  try {
    return await readFile(join(root, environmentsPath), 'utf8')
  } catch (error) {
    if ((error as NodeJS.ErrnoException).code === 'ENOENT') return undefined
    throw new EnvironmentsRefusal(
      'environments_unreadable',
      `${environmentsPath} cannot be read: ${(error as Error).message}.`,
      'Make the file readable, then run the command again.',
    )
  }
}

const jsonOf = (text: string): unknown => {
  try {
    return JSON.parse(text) as unknown
  } catch {
    throw new EnvironmentsRefusal('environments_invalid', `${environmentsPath} is not JSON.`, fixIt)
  }
}

/** Refuses a branch route to a reserved name before the schema check, so the code is stable. */
function refuseReservedBranchRoutes(value: unknown): void {
  const routes = (value as { routes?: unknown } | null)?.routes
  if (!Array.isArray(routes)) return
  for (const route of routes as { branch?: unknown; to?: unknown }[]) {
    if (typeof route.branch !== 'string' || typeof route.to !== 'string') continue
    if (isReserved(route.to))
      throw new EnvironmentsRefusal(
        'environment_name_reserved',
        `The branch route for ${route.branch} leads to ${route.to}, and no branch may create production, prod or live.`,
        `Route a tag to ${route.to} instead, or pick another name. ${fixIt}`,
      )
  }
}

/** Refuses a fixed route target that names no listed environment, and a branch route to a production environment. */
function refuseUnknownTargets(doc: EnvironmentsDoc): void {
  for (const route of doc.routes ?? []) {
    if (isTemplate(route.to)) continue
    const entry = doc.environments[route.to]
    if (entry === undefined)
      throw new EnvironmentsRefusal(
        'environment_unknown',
        `A route leads to ${route.to}, and the file lists no environment by that name.`,
        `Add ${route.to} under environments, or change the route. ${fixIt}`,
      )
    if ('branch' in route && entry.rules === 'production')
      throw new EnvironmentsRefusal(
        'environment_name_reserved',
        `The branch route for ${route.branch} leads to ${route.to}, which has production rules, and no branch may lead to production.`,
        `Route a tag to ${route.to} instead. ${fixIt}`,
      )
  }
}

/** Checks a parsed environments file: reserved branch targets, the schema, then the route targets. */
function checkedEnvironments(value: unknown): EnvironmentsDoc {
  refuseReservedBranchRoutes(value)
  const checked = checkEnvironments(value)
  if (!checked.ok) {
    const found = checked.problems.map((one) => `${one.path} ${one.message}`).join('; ')
    throw new EnvironmentsRefusal(
      'environments_invalid',
      `${environmentsPath} does not match the environments contract: ${found}.`,
      fixIt,
    )
  }
  refuseUnknownTargets(checked.value)
  return checked.value
}

/** Reads the environments file of a project, checked, or undefined when there is none. */
export async function readEnvironmentsFile(root: string): Promise<EnvironmentsDoc | undefined> {
  const text = await textOf(root)
  return text === undefined ? undefined : checkedEnvironments(jsonOf(text))
}

/** Loads the environments file of a project, or the one environment named for the target when there is none. */
export async function loadEnvironments(root: string, target: string): Promise<EnvironmentsDoc> {
  return (await readEnvironmentsFile(root)) ?? defaultEnvironments(target)
}
