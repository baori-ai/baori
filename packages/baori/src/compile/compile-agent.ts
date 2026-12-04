import { existsSync } from 'node:fs'
import { basename, extname, join, relative, resolve } from 'node:path'

import {
  checkPlan,
  explain,
  type Connections,
  type ConnectorTools,
  type Plan,
} from '@baori/contract'

import { committedToolsOf } from '../connectors/builtin/builtin-tools.js'
import { checkBuiltInGrants, checkConnectorGrants } from '../connectors/grants.js'

import { invalidPlan } from '../errors/flow.js'
import { runConfig } from './config/run-config.js'
import type { BaoriConfig } from '../project/define-config.js'
import { loadProject } from '../project/load-project.js'
import { buildInChild } from './evaluate/run-child.js'
import { recheckPlan } from './recheck/plan-declarations.js'
import { checkOwnGrants } from './memory/grants.js'
import { checkShapeRecords } from './memory/shape-record.js'
import { longFlowWarnings } from './shape/long-flow.js'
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
  /** The config export of baori.config.ts as the sealed config child read it, given with connections. */
  readonly config?: BaoriConfig
  /** The compiled connector tools, when the build has them already; else the committed pins give them. */
  readonly tools?: ConnectorTools
}

/** A plan and what the compiler wants a person to see about it. */
export interface Compiled {
  readonly plan: Plan
  readonly warnings: readonly CompileWarning[]
  /** What the build tells a person about the plan, such as an approval taking the default timing. */
  readonly notices: readonly string[]
}

/** Compiles one agent into its plan, or stops with the first BuildError. Nothing is written. */
export async function compileAgent(options: CompileOptions): Promise<Plan> {
  return (await compileWithWarnings(options)).plan
}

const classOf = (options: CompileOptions, file: string): string =>
  options.exportName ?? basename(file, extname(file))

/** The connections and the project config, read by the sealed config child unless given. */
async function configOf(options: CompileOptions): Promise<[Connections, BaoriConfig]> {
  const { connections, config, root } = options
  const unread = config === undefined && existsSync(join(root, 'baori.config.ts'))
  if (connections !== undefined && !unread) return [connections, config ?? {}]
  const read = await runConfig(root)
  return [connections ?? read.connections, config ?? read.project ?? {}]
}

/** compileAgent with its warnings. A warning stops nothing. */
export async function compileWithWarnings(options: CompileOptions): Promise<Compiled> {
  const [connections, config] = await configOf(options)
  const project = await loadProject(options.root, connections, config)
  const tools = options.tools ?? committedToolsOf(project, connections)
  const granting = {
    agent: options.agent,
    file: project.manifestFile(options.agent),
    manifest: project.manifest(options.agent),
  }
  checkBuiltInGrants(granting, connections, project.readOnlyAgents)
  checkConnectorGrants(granting, connections, tools)
  checkOwnGrants(project, options.agent)
  const file = resolve(project.root, options.module ?? project.classFile(options.agent))
  const built = await buildInChild({
    root: project.root,
    file,
    name: options.exportName ?? 'default',
    agent: options.agent,
    limitMs: options.limitMs ?? 10_000,
    connections,
    config,
    tools,
  })
  const plan = built.plan as Plan
  const checked = checkPlan(plan)
  if (!checked.ok)
    throw invalidPlan(classOf(options, file), explain(checked.problems).replace(/\n/g, '; '))
  const subject = `${options.agent} in ${relative(project.root, file)}`
  recheckPlan(checked.value, project, { agent: options.agent, subject })
  checkShapeRecords(project.root, checked.value)
  return {
    plan: checked.value,
    warnings: [
      ...unusedDeclarations(project, options.agent, checked.value),
      ...longFlowWarnings(checked.value, relative(project.root, file)),
    ],
    notices: built.notices,
  }
}
