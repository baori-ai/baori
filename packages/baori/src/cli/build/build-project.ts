import { dirname, resolve } from 'node:path'

import { walkPlan, type Entries, type Models, type Plan } from '@baori/contract'

import { compileWithWarnings, type CompileOptions } from '../../compile/compile-agent.js'
import type { ConfigCompiled } from '../../compile/config/child-main.js'
import { runConfig } from '../../compile/config/run-config.js'
import { compileEntries, entriesText } from '../../compile/entries/compile-entries.js'
import { crossCheck } from '../../compile/entries/cross-check.js'
import { localTarget, openRouteWarnings } from '../../compile/entries/open-routes.js'
import { readEntries } from '../../compile/entries/run-entries.js'
import type { CompileWarning } from '../../compile/unused.js'
import { hostNotices } from '../../connectors/openapi/hosts.js'
import { noAgents } from '../../errors/cli.js'
import { loadProject, type Project } from '../../project/load-project.js'
import { modelDrivers } from '../../models/registry.js'
import { gitAt } from '../../release/source/git.js'
import { refuseTrackedCases } from '../../release/source/source-archive.js'
import { checkStorageDrivers, storageDrivers } from '../../store/storage-drivers.js'
import { checkMeaning } from '../../store/knowledge-meaning.js'
import { compileModels } from '../../models/compile-models.js'
import { checkSkills } from '../../models/skill/skill-text.js'
import { writeConfigFiles, writeModelsFile, writeToolsFile } from './config-files.js'
import { projectTools, type BuildSeams } from './connectors.js'
import { checkEnvIgnored, ensureIgnored } from './gitignore.js'
import { plansFolder, writeEntriesFile, writePlans } from './plans-folder.js'

/** One agent's line of the summary. */
export interface BuiltAgent {
  readonly name: string
  readonly module: string | null
  readonly steps: number
  readonly warnings: readonly CompileWarning[]
  readonly plan: string
}

/** What a build did: the summary, and what dev goes on with. */
export interface Built {
  readonly project: Project
  readonly agents: readonly BuiltAgent[]
  readonly plans: readonly Plan[]
  readonly entries: Entries
  /** What the ways in want a person to see: a declared kind with no route, a kind not offered yet. */
  readonly entryWarnings: readonly CompileWarning[]
}

function stepsIn(plan: Plan): number {
  let count = 0
  walkPlan(plan, () => {
    count += 1
  })
  return count
}

/** The agents to build, looked up in the layout before any path is built. */
function targetsOf(project: Project, agent: string | undefined): readonly string[] {
  if (agent === undefined) {
    if (project.agents.length === 0) throw noAgents(project.root.split('/').at(-1) ?? '')
    return project.agents
  }
  project.manifestFile(agent)
  return [agent]
}

/** The compiled models when the project has config/models.ts, read beside each agent's module folder. */
function modelsOf(
  project: Project,
  config: ConfigCompiled,
  plans: readonly { agent: string; plan: Plan }[],
): Models | undefined {
  const { root } = project
  const agents = plans.map((one) => ({
    ...one,
    folder: resolve(dirname(resolve(root, project.manifestFile(one.agent))), '..', '..'),
  }))
  agents.forEach(checkSkills)
  if (config.models === undefined) return undefined
  checkMeaning(plans, storageDrivers(root))
  return compileModels({
    specs: config.models,
    drivers: modelDrivers(root),
    connections: config.connections,
    agents,
  })
}

const quiet = (): void => undefined

/** What a build is told: where it is for, and what the command that runs it lends it. */
export interface BuildOptions extends BuildSeams {
  /** Where the build is for; localhost unless named. */
  readonly target?: string
}

/** Refuses a project whose git tracks a real case, reads config/ and app/, and checks the pinned tool lists before any agent is compiled. */
async function openProject(root: string, seams: BuildSeams) {
  checkEnvIgnored(root)
  refuseTrackedCases(gitAt(root))
  const config = await runConfig(root)
  checkStorageDrivers(storageDrivers(root), config.compiledStore)
  for (const line of hostNotices(root, config.connections)) (seams.warn ?? quiet)(line)
  const project = await loadProject(root, config.connections, config.project)
  const tools = await projectTools(project, config.connections, seams)
  return { project, config, tools }
}

/** Compiles each target in turn, telling each notice of its build as it comes. */
async function compileAll(
  names: readonly string[],
  shared: Omit<CompileOptions, 'agent'>,
  warn: (line: string) => void,
) {
  const compiled = []
  for (const name of names) {
    const one = await compileWithWarnings({ ...shared, agent: name })
    for (const line of one.notices) warn(`notice: ${line}`)
    compiled.push({ name, ...one })
  }
  return compiled
}

/** Compiles every target first and writes only when all pass, so one failure leaves the folder as it was. */
export async function buildProject(
  root: string,
  agent?: string,
  options: BuildOptions = {},
): Promise<Built> {
  const { project, config, tools } = await openProject(root, options)
  const shared = { root, connections: config.connections, config: project.config, tools }
  const compiled = await compileAll(targetsOf(project, agent), shared, options.warn ?? quiet)
  const entries = compileEntries(project, await readEntries(project))
  const byAgent = new Map(compiled.map(({ name, plan }) => [name, plan]))
  const entryWarnings = [
    ...crossCheck(project, entries, byAgent),
    ...openRouteWarnings(entries, options.target ?? localTarget),
  ]
  const plans = compiled.map(({ name, plan }) => ({ agent: name, plan }))
  const models = modelsOf(project, config, plans)
  writePlans(project.root, { plans, whole: agent === undefined })
  writeEntriesFile(project.root, entriesText(entries))
  writeConfigFiles(project.root, config)
  writeToolsFile(project.root, tools)
  if (models !== undefined) writeModelsFile(project.root, models)
  ensureIgnored(project.root)
  return {
    project,
    entries,
    entryWarnings,
    plans: compiled.map(({ plan }) => plan),
    agents: compiled.map(({ name, plan, warnings }) => ({
      name,
      module: project.moduleOf(name) ?? null,
      steps: stepsIn(plan),
      warnings,
      plan: `${plansFolder}/${name}.json`,
    })),
  }
}
