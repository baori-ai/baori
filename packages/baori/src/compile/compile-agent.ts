import { relative, resolve } from 'node:path'

import { checkPlan, explain, type Plan } from '@baori/contract'

import { moduleFailed, notAnAgent } from '../errors/declarations.js'
import { invalidPlan } from '../errors/flow.js'
import { checkConnections } from '../project/connections.js'
import { loadModule, loadProject } from '../project/load-project.js'
import { Agent } from '../steps/Agent.js'
import { buildPlan } from './build-plan.js'
import { serializePlan } from './emit/serialize.js'
import { evaluateInChild } from './evaluate/run-child.js'
import { unusedDeclarations, type CompileWarning } from './unused.js'

/**
 * What to compile: the project folder and the agent's name, with optional overrides. module here is
 * a code file path, relative to the root, in place of the agent's class file. It is not the plan's
 * module, which is always the folder under app/ that holds the agent.
 */
export interface CompileOptions {
  readonly root: string
  readonly agent: string
  readonly module?: string
  readonly exportName?: string
  readonly limitMs?: number
}

async function exportOf(file: string, name: string, root: string): Promise<unknown> {
  try {
    return (await loadModule(file))[name]
  } catch {
    throw moduleFailed(relative(root, file))
  }
}

async function agentOf(file: string, name: string, root: string): Promise<Agent> {
  const cls = await exportOf(file, name, root)
  const agent: unknown = typeof cls === 'function' ? Reflect.construct(cls, []) : undefined
  if (!(agent instanceof Agent)) throw notAnAgent(name, relative(root, file))
  return agent
}

/** A plan and what the compiler wants a person to see about it. */
export interface Compiled {
  readonly plan: Plan
  readonly warnings: readonly CompileWarning[]
}

/** Compiles one agent into its plan, or stops with the first BuildError. Nothing is written. */
export async function compileAgent(options: CompileOptions): Promise<Plan> {
  return (await compileWithWarnings(options)).plan
}

/** compileAgent with its warnings. A warning stops nothing. */
export async function compileWithWarnings(options: CompileOptions): Promise<Compiled> {
  const project = await loadProject(options.root)
  const manifest = project.manifest(options.agent)
  const file = resolve(project.root, options.module ?? project.classFile(options.agent))
  const name = options.exportName ?? 'default'
  const agent = await agentOf(file, name, project.root)
  const limitMs = options.limitMs ?? 10_000
  const outcomes = await evaluateInChild({
    root: project.root,
    file,
    name,
    agent: options.agent,
    limitMs,
  })
  const cls = agent.constructor.name
  const unit = { name: options.agent, cls, manifest, project, outcomes, prefix: '', sub: false }
  const plan = serializePlan(buildPlan(unit, agent))
  checkConnections(project, plan)
  const checked = checkPlan(plan)
  if (!checked.ok) throw invalidPlan(cls, explain(checked.problems).replace(/\n/g, '; '))
  return {
    plan: checked.value,
    warnings: unusedDeclarations(project, options.agent, checked.value),
  }
}
