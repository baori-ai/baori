import { basename, extname, resolve } from 'node:path'

import {
  checkPlan,
  explain,
  type Connections,
  type ConnectorTools,
  type Plan,
} from '@baori/contract'

import { committedTools } from '../connectors/committed-tools.js'
import { checkConnectorGrants } from '../connectors/grants.js'

import { invalidPlan } from '../errors/flow.js'
import { runConfig } from './config/run-config.js'
import { loadProject } from '../project/load-project.js'
import { buildInChild } from './evaluate/run-child.js'
import { checkOwnGrants } from './memory/grants.js'
import { checkShapeRecords } from './memory/shape-record.js'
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
  /** The compiled connections, when the build has loaded config/ already. */
  readonly connections?: Connections
  /** The compiled connector tools, when the build has them already; else the committed pins give them. */
  readonly tools?: ConnectorTools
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

const classOf = (options: CompileOptions, file: string): string =>
  options.exportName ?? basename(file, extname(file))

/** compileAgent with its warnings. A warning stops nothing. */
export async function compileWithWarnings(options: CompileOptions): Promise<Compiled> {
  const connections = options.connections ?? (await runConfig(options.root)).connections
  const project = await loadProject(options.root, connections)
  const tools = options.tools ?? committedTools(project.root, connections)
  const granting = {
    agent: options.agent,
    file: project.manifestFile(options.agent),
    manifest: project.manifest(options.agent),
  }
  checkConnectorGrants(granting, connections, tools)
  checkOwnGrants(project, options.agent)
  const file = resolve(project.root, options.module ?? project.classFile(options.agent))
  const plan = (await buildInChild({
    root: project.root,
    file,
    name: options.exportName ?? 'default',
    agent: options.agent,
    limitMs: options.limitMs ?? 10_000,
    connections,
    tools,
  })) as Plan
  const checked = checkPlan(plan)
  if (!checked.ok)
    throw invalidPlan(classOf(options, file), explain(checked.problems).replace(/\n/g, '; '))
  checkShapeRecords(project.root, checked.value)
  return {
    plan: checked.value,
    warnings: unusedDeclarations(project, options.agent, checked.value),
  }
}
