import type { Plan, Step } from '@baori/contract'

import { notGranted, othersOwn } from '../../errors/memory/memory.js'
import type { Where } from '../../errors/where.js'
import type { Project } from '../../project/load-project.js'
import type { StoreKind } from '../../project/store-files.js'
import { declared, type Request } from '../resolve/request.js'
import type { CompileWarning } from '../unused.js'

/** The grant a line needs: recall reads, remember and forget write, search reads. */
export function grantOf(name: string, verb: string): string {
  return `${name}:${verb === 'remember' || verb === 'forget' ? 'write' : 'read'}`
}

/** Refuses a memory or knowledge line whose grant agent.yaml does not give, naming the line to add. */
export function checkGranted(request: Request, name: string, verb: string): void {
  const { unit, line } = request
  const kind = verb === 'search' ? 'knowledge' : 'memory'
  const granted: readonly string[] = unit.manifest[kind] ?? []
  const grant = grantOf(name, verb)
  if (granted.includes(grant)) return
  const where: Where = line.where
  const writeOnly = verb === 'recall' && granted.includes(`${name}:write`)
  throw notGranted(declared(request, where.cls), { where, verb, name, grant, writeOnly })
}

/** Refuses a grant on a class that another agent keeps in its own folder. */
export function checkOwnGrants(project: Project, agent: string): void {
  const manifest = project.manifest(agent)
  const grants: [StoreKind, string][] = [
    ...(manifest.memory ?? []).map((grant): [StoreKind, string] => ['memory', grant]),
    ...(manifest.knowledge ?? []).map((grant): [StoreKind, string] => ['knowledge', grant]),
  ]
  for (const [kind, grant] of grants) {
    const home = project.storeHome(kind, grant.replace(/:(read|write)$/, ''))
    if (home?.agent === undefined || home.agent === agent) continue
    const manifestFile = project.manifestFile(agent)
    throw othersOwn({ agent, manifest: manifestFile, grant, file: home.file, owner: home.agent })
  }
}

function storeGrantsUsed(steps: readonly Step[], used = new Set<string>()): Set<string> {
  for (const step of steps) {
    if (step.kind === 'memory') used.add(grantOf(step.memory, step.verb))
    if (step.kind === 'knowledge') used.add(grantOf(step.set, step.verb))
    if ('steps' in step && Array.isArray(step.steps)) storeGrantsUsed(step.steps, used)
    if (step.orUse !== undefined) storeGrantsUsed([step.orUse], used)
  }
  return used
}

/** The memory and knowledge grants no line of the agent's own plan, fallbacks included, uses: each warns. */
export function unusedStoreGrants(
  project: Pick<Project, 'manifest' | 'manifestFile'>,
  agent: string,
  plan: Plan,
): CompileWarning[] {
  const used = storeGrantsUsed(plan.steps)
  const manifest = project.manifest(agent)
  const file = project.manifestFile(agent)
  const sections = [
    ['memory', manifest.memory ?? []],
    ['knowledge', manifest.knowledge ?? []],
  ] as const
  return sections.flatMap(([section, grants]) =>
    grants
      .filter((grant) => !used.has(grant))
      .map((grant) => ({
        file,
        message: `${file} grants ${grant} under ${section}:, and no line of the ${agent} plan uses it. Use it in the flow, or remove it.`,
      })),
  )
}
