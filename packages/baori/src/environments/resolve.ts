/**
 * Resolving a branch or tag to its environment (I23). The first route that matches wins. A {match} route turns the
 * branch into the name (feature/Invoice_Bot gives feature-invoice-bot); a branch never resolves to production, prod,
 * live or an environment with production rules. A file with no routes and one environment resolves every branch to
 * that one, unless it has production rules. Across several branches, a second branch that resolves to a name the
 * first one took is refused with environment_name_clash, and the first keeps its environment.
 */
import type { EnvironmentsDoc } from '@baori/contract'

import type { EnvironmentsFile, ResolvedEnvironment, SeamError } from '../seams/ai-first.js'
import { loadEnvironments } from './load.js'
import {
  EnvironmentsRefusal,
  isEnvironmentName,
  isReserved,
  isTemplate,
  matchOf,
  refusalOf,
  targetOf,
} from './names.js'

type EnvironmentRoute = NonNullable<EnvironmentsDoc['routes']>[number]

/** Which kind of name is resolved: a branch, or a tag (the only road to production). */
export type RefKind = 'branch' | 'tag'

const routeName = (route: EnvironmentRoute, kind: RefKind): string | undefined =>
  kind === 'branch'
    ? 'branch' in route
      ? route.branch
      : undefined
    : 'tag' in route
      ? route.tag
      : undefined

const refuse = (code: string, sentence: string, nextStep: string): never => {
  throw new EnvironmentsRefusal(code, sentence, nextStep)
}

/** Refuses an environment with production rules for a branch: only a tag leads there. */
function refuseProduction(kind: RefKind, name: string, rules: string): void {
  if (kind === 'branch' && (isReserved(name) || rules === 'production'))
    refuse(
      'environment_name_reserved',
      `A branch would resolve to ${name}, and no branch may lead to production, prod or live.`,
      'Rename the branch, or release production from a tag.',
    )
}

function defaultOf(doc: EnvironmentsDoc, kind: RefKind, name: string): ResolvedEnvironment {
  const [only] = Object.entries(doc.environments)
  if (only === undefined || Object.keys(doc.environments).length !== 1)
    return refuse(
      'environment_no_route',
      `No route in the environments file matches ${name}.`,
      'Add a route for it under routes in .baori/config/environments.json.',
    )
  refuseProduction(kind, only[0], only[1].rules)
  return { name: only[0], from: 'default', environment: only[1] }
}

function resolvedOf(
  doc: EnvironmentsDoc,
  kind: RefKind,
  { route, match }: { readonly route: EnvironmentRoute; readonly match: string },
): ResolvedEnvironment {
  const name = targetOf(route.to, match)
  if (!isEnvironmentName(name))
    refuse(
      'environment_name_invalid',
      `${match} gives no usable environment name.`,
      'Rename the branch with letters or digits, or add a route with a fixed name.',
    )
  const environment = doc.environments[name] ?? { rules: 'test' as const }
  refuseProduction(kind, name, environment.rules)
  const days = route.expires_after_days ?? environment.expires_after_days
  return {
    name,
    from: kind,
    environment,
    ...(days === undefined ? {} : { expires_after_days: days }),
  }
}

/** Resolves one branch or tag to its environment, or throws an EnvironmentsRefusal. */
export function resolveRef(doc: EnvironmentsDoc, kind: RefKind, name: string): ResolvedEnvironment {
  const routes = doc.routes ?? []
  if (routes.length === 0) return defaultOf(doc, kind, name)
  for (const route of routes) {
    const pattern = routeName(route, kind)
    const match = pattern === undefined ? undefined : matchOf(pattern, name)
    if (match !== undefined) return resolvedOf(doc, kind, { route, match })
  }
  return refuse(
    'environment_no_route',
    `No ${kind} route in the environments file matches ${name}.`,
    'Add a route for it under routes in .baori/config/environments.json.',
  )
}

/** Resolves one branch, giving the refusal as a SeamError. */
export function resolveBranch(
  doc: EnvironmentsDoc,
  branch: string,
): ResolvedEnvironment | SeamError {
  try {
    return resolveRef(doc, 'branch', branch)
  } catch (error) {
    if (error instanceof EnvironmentsRefusal) return refusalOf(error)
    throw error
  }
}

const templated = (doc: EnvironmentsDoc, branch: string): boolean =>
  (doc.routes ?? []).some((route) => {
    const pattern = routeName(route, 'branch')
    return pattern !== undefined && matchOf(pattern, branch) !== undefined && isTemplate(route.to)
  })

/**
 * Resolves several branches in order. A {match} name another branch already took is refused with
 * environment_name_clash; the branch that took it first keeps it, untouched.
 */
export function resolveBranches(
  doc: EnvironmentsDoc,
  branches: readonly string[],
): ReadonlyMap<string, ResolvedEnvironment | SeamError> {
  const taken = new Map<string, string>()
  const results = new Map<string, ResolvedEnvironment | SeamError>()
  for (const branch of branches) {
    const result = resolveBranch(doc, branch)
    const owner = 'name' in result ? taken.get(result.name) : undefined
    if ('name' in result && owner !== undefined && owner !== branch && templated(doc, branch)) {
      results.set(branch, {
        code: 'environment_name_clash',
        next_step: `Branch ${branch} resolves to ${result.name}, which branch ${owner} already has. Rename branch ${branch}, or route it to another name.`,
      })
      continue
    }
    if ('name' in result && owner === undefined) taken.set(result.name, branch)
    results.set(branch, result)
  }
  return results
}

/** The environments file seam: load with an absent file as one environment named for the target, then resolve. */
export function environmentsFile(target: string): EnvironmentsFile {
  return {
    load: (root) => loadEnvironments(root, target),
    resolve: resolveBranch,
  }
}
